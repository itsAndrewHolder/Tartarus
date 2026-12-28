package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.17a: no test here passes --no-cache. check --only, --lane-profile and
// diff never read or write the gate cache, and a full verify replays only a
// run of identical inputs (slice, flags, image, binary) from the same
// verification, which shares one fresh TARTARUS_CACHE_DIR with make dogfood;
// no test reads anything a replay changes (only the " (cached)" suffix).
//
// A test that reaches it runs the binary, so the closure table makes it
// depend on every main package's code (CP 7.19e).
//
//tartarus:closure binary
func requireE2E(t *testing.T) (binPath, imageName, repoRoot string) {
	t.Helper()
	if os.Getenv("TARTARUS_E2E") != "1" {
		t.Skip("set TARTARUS_E2E=1 to run Docker E2E verification")
	}
	binPath = os.Getenv("TARTARUS_BIN")
	if binPath == "" {
		binPath = "../../bin/tartarus"
	}
	absBin, err := filepath.Abs(binPath)
	if err != nil {
		t.Fatalf("resolve TARTARUS_BIN: %v", err)
	}
	if e2eRun.bin != "" {
		// CP 7.19b: every invocation takes a sandbox slot (run_test.go).
		absBin = e2eRun.bin
	}
	imageName = os.Getenv("TARTARUS_IMAGE")
	if imageName == "" {
		imageName = "tartarus:dev"
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot = filepath.Clean(filepath.Join(wd, "..", ".."))
	return absBin, imageName, repoRoot
}

// cleanRoomCoreDir returns a fresh "core" directory inside a temporary git
// repository that also holds the repo's docs/specs and docs/cleanroom, so the
// copied clean-room slices (t_json, t_sha256) resolve their manifest's
// ../../docs paths inside the repository boundary.
func cleanRoomCoreDir(t *testing.T, root string) string {
	t.Helper()
	base := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", base).CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v\n%s", base, err, out)
	}
	for _, d := range []string{"specs", "cleanroom"} {
		src := filepath.Join(root, "docs", d)
		if _, err := os.Stat(src); err == nil {
			copyDir(t, src, filepath.Join(base, "docs", d))
		}
	}
	core := filepath.Join(base, "core")
	if err := os.MkdirAll(core, 0755); err != nil {
		t.Fatal(err)
	}
	return core
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0755)
		}
		base := filepath.Base(path)
		if base == contract.LockFilename || base == contract.StateFilename || base == contract.RatchetFilename {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0644)
	})
	if err != nil {
		t.Fatalf("copy dir %s -> %s: %v", src, dst, err)
	}
}

func copyLockedSlice(t *testing.T, src, dst string) {
	t.Helper()
	copyDir(t, src, dst)
	lock, err := os.ReadFile(filepath.Join(src, contract.LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, contract.LockFilename), lock, 0644); err != nil {
		t.Fatal(err)
	}
}

func copyOsSlice(t *testing.T, root, dir string) {
	t.Helper()
	copyDir(t, fixture(root, "core", "t_os"), dir)
	copyLockedSlice(t, fixture(root, "core", "t_u64"), filepath.Join(filepath.Dir(dir), "t_u64"))
	copyLockedSlice(t, fixture(root, "core", "t_f64"), filepath.Join(filepath.Dir(dir), "t_f64"))
}

func runTartarusJSON(t *testing.T, bin string, args ...string) (int, diag.Report, string) {
	t.Helper()
	return runTartarusJSONEnv(t, nil, bin, args...)
}

// runTartarusJSONEnv is runTartarusJSON with variables added to the environment.
func runTartarusJSONEnv(t *testing.T, env []string, bin string, args ...string) (int, diag.Report, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec tartarus %v: %v (stderr=%s)", args, err, stderr.String())
		}
	}
	var rep diag.Report
	if uerr := json.Unmarshal(stdout.Bytes(), &rep); uerr != nil {
		t.Fatalf("unmarshal report for %v: %v\nstdout:\n%s\nstderr:\n%s",
			args, uerr, stdout.String(), stderr.String())
	}
	if os.Getenv("TARTARUS_PROOF_LOG") == "1" {
		for _, line := range strings.Split(stderr.String(), "\n") {
			if strings.HasPrefix(line, "proof cache:") {
				t.Log(line)
			}
		}
		cached := 0
		for _, g := range rep.Gates {
			if g.Summary == "cached" || strings.HasSuffix(g.Summary, " (cached)") {
				cached++
			}
		}
		if cached > 0 {
			t.Logf("gate cache: %s: %d of %d gates reused", rep.Slice, cached, len(rep.Gates))
		}
	}
	return code, rep, stdout.String()
}

func TestDoctorE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, _ := requireE2E(t)
	code, rep, raw := runTartarusJSON(t, bin, "doctor", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("doctor failed (exit=%d):\n%s", code, raw)
	}
	foundCScan := false
	for _, g := range rep.Gates {
		if g.Name == "doc-tartarus-cscan" && g.Status == diag.StatusPass {
			foundCScan = true
			break
		}
	}
	if !foundCScan {
		t.Fatalf("expected doc-tartarus-cscan pass in doctor report:\n%s", raw)
	}
}

// positiveExamples are those that TestPositiveExamplesE2E copies and locks.
var positiveExamples = []string{"ringbuf", "concurrent_counter", "cxx_ringbuf"}

func TestPositiveExamplesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	for _, name := range positiveExamples {
		t.Run(name, func(t *testing.T) {
			mirror := t.TempDir()
			workDir := filepath.Join(mirror, "examples", name)
			copyDir(t, fixture(root, "examples", name), workDir)
			mirrorFixtureDeps(t, root, mirror, fixture(root, "examples", name), map[string]bool{})

			// Lock contract via --phase contract on a temporary failing stub first
			m, err := contract.LoadManifest(workDir)
			if err != nil {
				t.Fatalf("load manifest: %v", err)
			}
			implPath := filepath.Join(workDir, m.Sources[0])
			realImpl, err := os.ReadFile(implPath)
			if err != nil {
				t.Fatal(err)
			}
			hdrData, err := os.ReadFile(filepath.Join(workDir, m.Header))
			if err != nil {
				t.Fatal(err)
			}
			_ = hdrData

			// Lock contract using a stub or directly lock when positive tests fail on stub
			stub := "#include \"" + m.Header + "\"\n"
			if name == "ringbuf" {
				stub += `t_ringbuf_status_t ringbuf_init(t_ringbuf_t *rb, t_u8 *backing, t_u32 capacity) { (void)rb; (void)backing; (void)capacity; return RINGBUF_ERR_ARG; }
t_ringbuf_status_t ringbuf_push(t_ringbuf_t *rb, t_u8 byte) { (void)rb; (void)byte; return RINGBUF_ERR_ARG; }
t_ringbuf_status_t ringbuf_pop(t_ringbuf_t *rb, t_u8 *out_byte) { (void)rb; (void)out_byte; return RINGBUF_ERR_ARG; }
t_ringbuf_status_t ringbuf_peek(const t_ringbuf_t *rb, t_u8 *out_byte) { (void)rb; (void)out_byte; return RINGBUF_ERR_ARG; }
t_u32 ringbuf_count(const t_ringbuf_t *rb) { (void)rb; return 0U; }
t_u32 ringbuf_capacity(const t_ringbuf_t *rb) { (void)rb; return 0U; }
t_bool ringbuf_is_empty(const t_ringbuf_t *rb) { (void)rb; return T_FALSE; }
t_bool ringbuf_is_full(const t_ringbuf_t *rb) { (void)rb; return T_FALSE; }
`
			} else if name == "cxx_ringbuf" {
				stub += `namespace cxx_ringbuf {
t_u32 drain_sum_u32(RingBuf<t_u32, 8U> &rb) noexcept { (void)rb; return 0U; }
}
`
			} else {
				stub += `t_counter_status_t counter_init(t_u32 limit) { (void)limit; return COUNTER_ERR_INIT; }
t_counter_status_t counter_add(t_u32 delta, t_u32 *out_value) { (void)delta; (void)out_value; return COUNTER_ERR_ARG; }
t_counter_status_t counter_get(t_u32 *out_value) { (void)out_value; return COUNTER_ERR_ARG; }
void counter_destroy(void) {}
`
			}
			if err := os.WriteFile(implPath, []byte(stub), 0644); err != nil {
				t.Fatal(err)
			}

			code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("contract phase failed on %s stub:\n%s", name, raw)
			}

			// Restore full implementation and run batched Layer 1 + Layer 4 verification
			if err := os.WriteFile(implPath, realImpl, 0644); err != nil {
				t.Fatal(err)
			}
			code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("verify phase failed on %s:\n%s", name, raw)
			}
		})
	}

	for _, name := range []string{"brownfield_legacy_crc", "quarantine_iconv"} {
		t.Run(name, func(t *testing.T) {
			workDir := t.TempDir()
			copyDir(t, fixture(root, "examples", name), workDir)

			code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("contract phase failed on %s:\n%s", name, raw)
			}

			code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("verify phase failed on %s:\n%s", name, raw)
			}
		})
	}
}

// stubConstDefs returns the external typed constant definitions of a real
// source ("const t_u32 X = ...;" at column 0, CP 5.12a), which a red-phase
// stub must keep: the header declares them extern and the tests use them.
func stubConstDefs(src string) string {
	var b strings.Builder
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "const ") && strings.Contains(line, "=") {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// Keep the fresh stub lock through the green lock checks. Its timestamp
// (and optional fields on older locks) differs from the checked-in lock.
// Then verify the restored sources with dogfood's exact inputs, so a shared
// run can replay clean gates. Standalone e2e still runs the full verify.
func verifyRehearsal(t *testing.T, bin, image, dir, original string) {
	t.Helper()
	const gate = "L0-core-lock-verify"
	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", gate, "--image", image, "--json")
	verified := false
	for _, g := range rep.Gates {
		if g.Name == gate && g.Status == diag.StatusPass {
			verified = true
		}
	}
	if code != 0 || rep.Status != diag.StatusPass || !verified {
		t.Fatalf("stub-derived lock did not verify:\n%s", raw)
	}
	lock, err := os.ReadFile(filepath.Join(original, contract.LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contract.LockFilename), lock, 0644); err != nil {
		t.Fatal(err)
	}
	code, rep, raw = runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass || len(rep.Gates) != 29 {
		t.Fatalf("verify phase failed on %s (gates=%d):\n%s", original, len(rep.Gates), raw)
	}
}

func TestDogfoodSelfVerifyE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("core_t_cscan", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, fixture(root, "core", "t_cscan"), workDir)
		_ = os.Remove(filepath.Join(workDir, contract.LockFilename))
		_ = os.Remove(filepath.Join(workDir, contract.StateFilename))

		lexPath := filepath.Join(workDir, "t_cscan_lex.c")
		realLex, err := os.ReadFile(lexPath)
		if err != nil {
			t.Fatal(err)
		}
		stub := `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "t_cscan.h"
void t_cscan_result_init(t_cscan_result_t *out) { (void)out; }
t_bool t_cscan_buffer(const t_u8 *buf, size_t len, t_bool is_cpp_ext, t_cscan_result_t *out) {
    (void)buf; (void)len; (void)is_cpp_ext; (void)out;
    return T_FALSE;
}
`
		stub += stubConstDefs(string(realLex))
		if err := os.WriteFile(lexPath, []byte(stub), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("contract phase failed on core/t_cscan stub:\n%s", raw)
		}
		if err := os.WriteFile(lexPath, realLex, 0644); err != nil {
			t.Fatal(err)
		}
		verifyRehearsal(t, bin, image, workDir, fixture(root, "core", "t_cscan"))
	})

	t.Run("core_t_json", func(t *testing.T) {
		workDir := filepath.Join(cleanRoomCoreDir(t, root), "t_json")
		copyDir(t, fixture(root, "core", "t_json"), workDir)
		_ = os.Remove(filepath.Join(workDir, contract.LockFilename))
		_ = os.Remove(filepath.Join(workDir, contract.StateFilename))

		srcPath := filepath.Join(workDir, "t_json.c")
		realSrc, err := os.ReadFile(srcPath)
		if err != nil {
			t.Fatal(err)
		}
		stub := `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"
t_json_status_t t_json_init(t_json_parser_t *p) { (void)p; return T_JSON_ERR_ARG; }
t_json_status_t t_json_parse(t_json_parser_t *p, const t_u8 *buf, t_u32 len, t_json_tok_t *tokens,
                             t_u32 max_tokens, t_u32 *out_count) {
    (void)p; (void)buf; (void)len; (void)tokens; (void)max_tokens; (void)out_count;
    return T_JSON_ERR_ARG;
}
t_json_status_t t_json_escape_str(const t_u8 *src, t_u32 src_len, t_u8 *dst, t_u32 dst_cap,
                                  t_u32 *out_len) {
    (void)src; (void)src_len; (void)dst; (void)dst_cap; (void)out_len;
    return T_JSON_ERR_ARG;
}
t_u32 t_json_table_entry(t_json_table_t tbl, t_u8 b) { (void)tbl; (void)b; return 0U; }
`
		stub += stubConstDefs(string(realSrc))
		if err := os.WriteFile(srcPath, []byte(stub), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("contract phase failed on core/t_json stub:\n%s", raw)
		}
		if err := os.WriteFile(srcPath, realSrc, 0644); err != nil {
			t.Fatal(err)
		}
		verifyRehearsal(t, bin, image, workDir, fixture(root, "core", "t_json"))
	})
}

// negativeFixtures is the table of single-defect fixtures under
// testdata/negative/ verified by TestNegativeFixturesE2E and schema-checked by
// TestReportSchemaE2E. Keep it in sync with testdata/negative/README.md.
var negativeFixtures = []struct {
	dir    string
	gate   string
	ruleID string
}{
	{"03_recursion", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	// CP 7.7 (Q22): one recursion fixture per tier, the C23 sibling of
	// Tier 2 and a quarantine shell; none is exempt (only mode: adopted is).
	{"36_recursion_tier0", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	{"37_recursion_tier1", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	{"38_recursion_tier2", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	{"100_recursion_c23", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	{"39_recursion_tier3", "L1-tartarus-lint", "T-L1-NO-RECURSION"},
	{"43_recursion_quarantine", "L1-quarantine-shell", "T-L1-NO-RECURSION"},
	{"31_tier0_u64opt", "L1-tartarus-lint", "T-L1-TIER0-U64OPT"},
	{"32_kernel_float_fail", "L1-tartarus-lint", "T-L1-KERNEL-NO-FLOAT"},
	{"34_asm_call_cliff", "L4-asm-check", "T-L4-ASM-CALL-CLIFF"},
	{"35_u64_repr", "L1-tartarus-lint", "T-L1-U64-OPAQUE"},
	{"33_size_budget", "L4-size", "T-L4-SIZE-BUDGET"},
	{"41_dialect_c99_as_tier0", "L1-gcc", "T-GCC--Wdeclaration-after-statement"},
	{"42_gnu_analyzer_double_free", "L4-gcc-analyzer", "T-L4-GCC-ANALYZER"},
	{"52_cxx_source_as_c_tier", "L0-manifest", "T-L0-MANIFEST"},
	{"53_cbmc_cxx_assert_fail", "L5-cbmc", "T-L5-CBMC"},
	{"64_version_skew", "L0-version", "T-L0-VERSION-SKEW"},
	{"04_fn_macro", "L1-tartarus-lint", "T-L1-NO-FN-MACRO"},
	{"95_pp_conditional_in_tier0", "L1-tartarus-lint", "T-L1-PP-ALLOWLIST"},
	{"96_pp_fn_like_constant_body", "L1-tartarus-lint", "T-L1-PP-ALLOWLIST"},
	{"97_obj_macro_int_constant", "L1-tartarus-lint", "T-L1-OBJ-MACRO-ENUM"},
	{"98_f64_bare_mul", "L1-tartarus-lint", "T-L1-F64-OP"},
	{"05_backward_goto", "L1-tartarus-lint", "T-L1-GOTO-POLICY"},
	{"06_no_assert", "L1-tartarus-lint", "T-L1-ASSERT-DENSITY"},
	{"07_unbounded_loop", "L1-tartarus-lint", "T-L1-BOUNDED-LOOP"},
	{"08_mutable_global", "L1-tartarus-lint", "T-L1-PURE-GLOBALS"},
	{"09_memcmp_struct", "L1-tartarus-lint", "T-L1-NO-MEMCMP-STRUCT"},
	{"10_unlocked_shared", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"11_unsigned_wrap", "L4-asan-ubsan", "T-L4-ASAN-UBSAN"},
	{"12_uninit_msan", "L4-msan", "T-L4-MSAN"},
	{"13_strict_alias_tysan", "L4-tysan", "T-L4-TYSAN"},
	{"14_data_race_tsan", "L4-tsan", "T-L4-TSAN"},
	{"15_oob_asan", "L4-asan-ubsan", "T-L4-ASAN-UBSAN"},
	{"16_dos_canary", "L2-dos", "T-L2-DOS-CANARY"},
	{"17_dos_16bit_overflow", "L4-diff-exec", "T-L4-DIFF-DIVERGENCE"},
	{"18_sparc_unaligned", "L3-sparc-leon3", "T-L3-SPARC-TRAP"},
	{"19_endian_divergence", "L4-diff-exec", "T-L4-DIFF-DIVERGENCE"},
	{"20_win_llp64_long", "L4-win-llp64", "T-L4-WIN-LLP64"},
	{"21_cbmc_symbolic_bug", "L5-cbmc", "T-L5-CBMC"},
	{"22_quarantine_unjustified", "L1-quarantine-shell", "T-L1-QUARANTINE-UNJUSTIFIED"},
	{"23_quarantine_too_fat", "L1-quarantine-shell", "T-L1-QUARANTINE-FUNC-LEN"},
	{"24_oracle_behavior_drift", "L4-diff-exec", "T-L4-DIFF-DIVERGENCE"},
	{"27_line_length", "L1-tartarus-lint", "T-L1-LINE-LEN"},
	{"28_missing_safety_comment", "L1-tartarus-lint", "T-L1-SAFETY-COMMENT"},
	{"29_dos_large_stack_frame", "L1-tartarus-lint", "T-L1-STACK-FRAME"},
	{"30_missing_provenance", "L1-tartarus-lint", "T-L1-PROVENANCE-STAMP"},
	{"65_diff_uninit_res", "L4-msan", "T-L4-MSAN"},
	{"61_asan_located", "L4-asan-ubsan", "T-L4-ASAN-UBSAN"},
	{"93_static_check_false", "L1-tartarus-lint", "T-L1-STATIC-CHECK"},
	{"67_guest_assert_located", "L2-dos", "T-L2-DOS-ASSERT"},
	{"62_leon3_trap_located", "L3-sparc-leon3", "T-L3-SPARC-TRAP"},
	{"68_dos_div_located", "L2-dos", "T-L2-DOS-FAULT"},
	{"74_dos16_undef_extern", "L2-dos", "T-L2-DOS16-LINK"},
	{"99_dos32_int_width", "L2-dos", "T-L2-DOS-ASSERT"},
	{"82_asm_inline", "L1-asm-isolation", "T-L1-ASM-INLINE"},
	{"83_asm_undocumented", "L1-asm-isolation", "T-L1-ASM-UNDOCUMENTED"},
	{"84_asm_undeclared", "L1-asm-isolation", "T-L1-ASM-UNDECLARED"},
	{"106_feature_macro_define", "L0-manifest", "T-L0-FEATURE-MACRO"},
	{"107_feature_macro_cflag", "L0-manifest", "T-L0-FEATURE-MACRO"},
	{"108_indirect_selfdeadlock", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"109_abba_two_tus", "L1-tartarus-lint", "T-L1-LOCK-ORDER"},
	{"110_c11_22_11", "L1-tartarus-lint", "T-L1-MISRA-22-11"},
	{"111_c11_22_12", "L1-tartarus-lint", "T-L1-MISRA-22-12"},
	{"112_c11_22_13", "L1-tartarus-lint", "T-L1-MISRA-22-13"},
	{"113_c11_22_14", "L1-tartarus-lint", "T-L1-MISRA-22-14"},
	{"114_c11_22_15", "L1-tartarus-lint", "T-L1-MISRA-22-15"},
	{"115_c11_on_tier0", "L1-gcc", "T-GCC--Wdeclaration-after-statement"},
	{"116_c11_22_16", "L1-tartarus-lint", "T-L1-MISRA-22-16"},
	{"117_c11_22_17", "L1-tartarus-lint", "T-L1-MISRA-22-17"},
	{"118_c11_22_18", "L1-tartarus-lint", "T-L1-MISRA-22-18"},
	{"119_c11_22_19", "L1-tartarus-lint", "T-L1-MISRA-22-19"},
	{"120_c11_22_20", "L1-tartarus-lint", "T-L1-MISRA-22-20"},
	{"121_c11_21_26", "L1-tartarus-lint", "T-L1-MISRA-21-26"},
	{"122_atomic_unordered", "L1-tartarus-lint", "T-L1-ATOMIC-ORDER-EXPLICIT"},
	{"123_relaxed_publish", "L1-tartarus-lint", "T-L1-RELAXED-PUBLISH"},
	{"124_c11_21_25", "L1-tartarus-lint", "T-L1-MISRA-21-25"},
	{"125_c11_12_6", "L1-tartarus-lint", "T-L1-MISRA-12-6"},
	{"126_c11_11_10", "L1-tartarus-lint", "T-L1-MISRA-11-10"},
	{"127_c11_atomics_on_tier0", "L1-gcc", "T-GCC--Wpedantic"},
	{"128_stack_chain_freestanding", "L1-tartarus-lint", "T-L1-STACK-CALLGRAPH"},
	{"129_stack_chain_hosted", "L1-tartarus-lint", "T-L1-STACK-CALLGRAPH"},
	{"130_stack_budget_over", "L0-manifest", "T-L0-MANIFEST"},
	{"131_thread_create_direct", "L1-tartarus-lint", "T-L1-THREAD-CREATE"},
	{"132_thread_create_late", "L1-tartarus-lint", "T-L1-THREAD-CREATE"},
	{"133_assert_beside_asm", "L5-cbmc", "T-L5-CBMC"},
	// CP 9.13h: checks that passed although they had seen nothing.
	{"135_lock_depth", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"136_forged_exit_marker", "L2-dos", "T-L2-DOS-RUNTIME"},
	{"137_built_exit_marker", "L2-dos", "T-L2-DOS-RUNTIME"},
	{"138_dos_halt_canary", "L2-dos", "T-L2-DOS-CANARY"},
	{"139_tsan_failed_cas", "L4-tsan", "T-L4-TSAN"},
	{"140_tsan_plain_atomic", "L4-tsan", "T-L4-TSAN"},
	{"141_win_llp64_atomic_dep", "L4-win-llp64", "T-L4-WIN-LLP64"},
	{"142_c11_init_depth", "L1-tartarus-lint", "T-L1-MISRA-22-14"},
	{"143_lock_order_line", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	// CP 9.13i: ways to keep a finding out of a gate's sight.
	{"144_private_runtime_end", "L1-no-suppress", "T-L1-RUNTIME-PRIVATE"},
	{"145_sanitizer_off", "L1-no-suppress", "T-L1-SUPPRESSION"},
	{"146_addon_in_slice", "L1-cppcheck-misra", "T-MISRA-7.1"},
	{"147_untested_header_code", "L4-coverage", "T-L4-COVERAGE-FN"},
	{"148_sanitizer_hook", "L4-msan", "T-GATE-ACCOUNT"},
	// CP 9.13j: what the repaired cores and the lock rule must still see.
	{"149_atomic_word_unlocked", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"150_undef_after_quote", "L1-tartarus-lint", "T-L1-NO-FN-MACRO"},
	// CP 9.13l: what no proof harness asks, and what a harness or _Pragma may not say.
	{"151_unchecked_index", "L5-cbmc", "T-L5-EVERY-INPUT"},
	{"152_c11_atomic_unlocked", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"153_c11_atomic_more", "L1-tartarus-lint", "T-L1-CONCURRENT-LOCK"},
	{"154_pragma_operator", "L1-no-suppress", "T-L1-SUPPRESSION"},
	{"155_harness_text", "L1-cppcheck-misra", "T-MISRA-15.1"},
	// CP 9.13m: a function outside every proof, and proofs that say nothing.
	{"156_unreached_export", "L5-cbmc", "T-L5-UNREACHED"},
	{"157_empty_harness", "L5-cbmc", "T-L5-EMPTY-PROOF"},
	{"158_false_assumption", "L5-cbmc", "T-L5-EMPTY-PROOF"},
	{"159_call_against_assumption", "L5-cbmc", "T-L5-UNREACHED"},
	{"160_pasted_pragma", "L1-tartarus-lint", "T-L1-SUPPRESSION"},
	{"161_silent_harness", "L5-cbmc", "T-L5-EMPTY-PROOF"},
	{"162_harness_ends_with_one", "L5-cbmc", "T-L5-EMPTY-PROOF"},
	// CP 9.14: the note of an assembly file says more than its first instructions.
	{"163_asm_landing_mark", "L4-asm-check", "T-L4-ASM-LANDING"},
	{"164_ctx_stack_too_small", "L3-sparc-leon3", "T-L3-SPARC-TRAP"},
	// CP 9.15: a comment that an editor shows closed too early (Trojan Source).
	{"165_bidi_comment", "L1-tartarus-lint", "T-L1-UNICODE-BIDI"},
	{"166_text_not_utf8", "L1-tartarus-lint", "T-L1-TEXT-UTF8"},
	{"167_name_lookalike", "L1-tartarus-lint", "T-L1-TEXT-ASCII"},
	// CP 9.16: a header takes something back and names no pair for it.
	{"168_resource_undeclared", "L1-tartarus-lint", "T-L1-RESOURCE-UNDECLARED"},
	// CP 9.17: bytes leave that belong to no member, or that nobody wrote.
	{"169_padding_leak", "L1-tartarus-lint", "T-L1-PADDING-LEAK"},
	{"170_old_bytes", "L1-tartarus-lint", "T-L1-OLD-BYTES"},
	// CP 9.17: the size of a pointer where the size of what it points to is meant.
	{"171_sizeof_pointer", "L1-tartarus-lint", "T-L1-SIZEOF-POINTER"},
	// CP 9.18: state that a function keeps where its caller cannot see it.
	{"172_nonreentrant_call", "L1-tartarus-lint", "T-L1-NONREENTRANT"},
	{"173_static_buffer_return", "L1-tartarus-lint", "T-L1-NONREENTRANT"},
	{"174_nonreentrant_tier0", "L1-tartarus-lint", "T-L1-BANNED-LIBC"},
	{"175_div_int_min", "L1-tartarus-lint", "T-L1-DIV-INT-MIN"},
	{"134_cxx_bare_runtime", "L4-gcc-O2", "T-L4-GCC-O2-COMPILE"},
}

// mirrorFixtureDeps copies each dependency of the slice at src, and theirs,
// locked, to its place under mirror (the same path relative to root).
func mirrorFixtureDeps(t *testing.T, root, mirror, src string, seen map[string]bool) {
	t.Helper()
	m, err := contract.LoadManifest(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range m.Deps {
		dep := filepath.Clean(filepath.Join(src, filepath.FromSlash(d)))
		rel, err := filepath.Rel(root, dep)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("dependency %s of %s is outside the repository", d, src)
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		copyLockedSlice(t, fixture(root, filepath.ToSlash(rel)), filepath.Join(mirror, rel))
		mirrorFixtureDeps(t, root, mirror, dep, seen)
	}
}

// Both table tests compute their own locks. Use one timestamp per test
// process so identical fixtures have identical bytes. Only clean invocations
// may replay; the failing gate and both sets of assertions still run.
var negativeFixtureTime = time.Now().UTC().Format(time.RFC3339)

func negativeFixtureDir(t *testing.T, bin, image, root, name, gate string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(root, "testdata", "negative", name)
	if gate != "L0-manifest" {
		m, err := contract.LoadManifest(src)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Deps) > 0 {
			// CP 9.6: a fixture with core deps keeps its place under a
			// mirror of the repository, so its relative deps resolve.
			mirror := dir
			dir = filepath.Join(mirror, "testdata", "negative", name)
			mirrorFixtureDeps(t, root, mirror, src, map[string]bool{})
		}
	}
	copyDir(t, src, dir)
	if gate == "L0-manifest" {
		return dir
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.LegacyOracle != nil {
		code, _, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "contract", "--image", image, "--json")
		if code != 0 {
			t.Fatalf("oracle contract lock failed for %s:\n%s", name, raw)
		}
		return dir
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	lf.LockedAt = negativeFixtureTime
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNegativeFixturesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("94_extern_c_in_tier0_header", func(t *testing.T) {
		// CP 5.11: check an unlocked copy in the contract phase, whose
		// L0-polyglot-header rejects extern "C" in a Tier 0 header.
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "94_extern_c_in_tier0_header"), workDir)
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected failure:\n%s", raw)
		}
		found := false
		for _, d := range rep.Diagnostics {
			if d.Gate == "L0-polyglot-header" && d.RuleID == "T-L0-HEADER-POLYGLOT" &&
				d.Message == `Tier 0 headers carry no extern "C"; use the generated .hpp` && d.File == "xc.h" && d.Line == 8 {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing the Tier 0 extern \"C\" diagnostic: %+v", rep.Diagnostics)
		}
	})

	// CP 5.11: the generated .hpp is compiled as C++, so a header that is
	// good C89 but no C++ (a parameter named class) fails the same gate.
	t.Run("94_header_is_no_cxx", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "94_extern_c_in_tier0_header"), workDir)
		path := filepath.Join(workDir, "xc.h")
		header, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.NewReplacer("#ifdef __cplusplus\nextern \"C\" {\n#endif\n", "", "#ifdef __cplusplus\n}\n#endif\n", "",
			"xc_inc(t_u32 x)", "xc_inc(t_u32 class)").Replace(string(header))
		if strings.Contains(text, "extern") || !strings.Contains(text, "class") {
			t.Fatalf("the fixture's header changed:\n%s", header)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code == 0 || !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
			return d.Gate == "L0-polyglot-header" && d.Tool == "clang++" && d.Severity == "error"
		}) {
			t.Fatalf("clang++ must refuse the header:\n%s", raw)
		}
	})

	// CP 8.21a: a test program that halts with a t_os handle open fails
	// every posix lane gate that runs it (T-L4-HANDLE-LEAK), although it
	// exits 0; the uart lanes never run it. 105 leaves the handle open on an
	// error path of the slice itself, which L5's model OS finds as well
	// (T-L5-HANDLE-LEAK) and the L1 lint reports (T-M25-D4-13). A Go test,
	// not a transcript (CP 7.19c): it needs the set of gates that reported
	// the rule and the uart lanes' absence from it, like 101 above.
	handleLeak := func(t *testing.T, rel, program string) diag.Report {
		dir := mirrorOsFixture(t, root, rel, nil)
		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("%s must fail:\n%s", rel, raw)
		}
		byGate := map[string]bool{}
		for _, d := range rep.Diagnostics {
			if d.RuleID != "T-L4-HANDLE-LEAK" {
				continue
			}
			if d.File != program || !strings.Contains(d.Message, "T_OS_LEAK:1") {
				t.Errorf("T-L4-HANDLE-LEAK names the program and the count: %+v", d)
			}
			byGate[d.Gate] = true
		}
		t.Logf("T-L4-HANDLE-LEAK on: %v", byGate)
		for _, name := range []string{"L3-sparc-user", "L3-sparc64-user", "L4-gcc-O0", "L4-gcc-O2", "L4-clang-O2", "L4-asan-ubsan", "L4-musl", "L4-coverage", "L4-clang-O0", "L4-msan", "L4-tysan"} {
			if !byGate[name] {
				t.Errorf("no T-L4-HANDLE-LEAK on %s", name)
			}
		}
		for _, g := range rep.Gates {
			if g.Name == "L2-dos" && g.Status != diag.StatusPass {
				t.Errorf("L2-dos never runs %s and passes: %+v", program, g)
			}
		}
		return rep
	}
	hasRule := func(rep diag.Report, gate, rule, file string) bool {
		for _, d := range rep.Diagnostics {
			if d.Gate == gate && d.RuleID == rule && filepath.Base(d.File) == file {
				return true
			}
		}
		return false
	}
	t.Run("104_handle_leak", func(t *testing.T) {
		rep := handleLeak(t, "negative/104_handle_leak", "test_hl_leak.c")
		for _, d := range rep.Diagnostics {
			if d.RuleID == "T-L5-HANDLE-LEAK" {
				t.Errorf("the formal harness opens nothing: %+v", d)
			}
		}
	})
	t.Run("105_handle_leak_branch", func(t *testing.T) {
		rep := handleLeak(t, "negative/105_handle_leak_branch", "test_hlb_leak.c")
		l5 := false
		for _, d := range rep.Diagnostics {
			if d.Gate == "L5-cbmc" && d.RuleID == "T-L5-HANDLE-LEAK" {
				l5 = true
			}
		}
		if !l5 {
			t.Errorf("L5 must find the error path that leaves the file open (T-L5-HANDLE-LEAK): %+v", rep.Diagnostics)
		}
		if !hasRule(rep, "L1-tartarus-lint", "T-M25-D4-13", "hlb.c") {
			t.Errorf("the L1 lint must report the leaking path in hlb.c (T-M25-D4-13): %+v", rep.Diagnostics)
		}
	})

	t.Run("68_fn_macro_in_include", func(t *testing.T) {
		dir := filepath.Join(root, "testdata", "negative", "68_fn_macro_in_include")
		defer acquireProcessSlot(t)() // in-process internal/docker: CP 7.19d
		// CP 7.19d: internal/docker now waits for its slot inside this
		// context, so the bound covers the wait as well as the run.
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		report, err := docker.RunInSandbox(ctx, image, dir, "verify-fast",
			"--slice-dir=/workspace/src/slice")
		if err != nil {
			t.Fatal(err)
		}
		assertFinding(t, report, planted{"L1-tartarus-lint", "T-L1-NO-FN-MACRO", "include/owned_macro.h", 4, `'ADD_IT'`})
		for _, d := range report.Diagnostics {
			if d.RuleID == "T-L1-NO-FN-MACRO" && filepath.Base(d.File) == "owned_macro.h" &&
				d.Line == 4 && strings.Contains(d.Message, "ADD_IT") {
				return
			}
		}
		t.Fatalf("missing diagnostic on the owned header outside the slice: %+v", report.Diagnostics)
	})

	t.Run("69_assert_form_hot_side_effect", func(t *testing.T) {
		dir := lockFixture(t, root, "69_assert_form_hot_side_effect")
		code, report, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("invalid hot assert passed:\n%s", raw)
		}
		assertFinding(t, report, planted{"L1-tartarus-lint", "T-L1-ASSERT-FORM", "check.c", 6, `condition has side effects`})
	})

	t.Run("70_assert_site_collision", func(t *testing.T) {
		dir := lockFixture(t, root, "70_assert_site_collision")
		out := filepath.Join(t.TempDir(), "build")
		raw, err := exec.Command(bin, "build", dir, "--target", "native", "--out", out, "--image", image, "--json").CombinedOutput()
		if err == nil {
			t.Fatalf("colliding build passed:\n%s", raw)
		}
		for _, want := range []string{"assertcollision/check.c:6", "assertcollision/check.c:7", "site_salts", "assertcollision_check:2"} {
			if !strings.Contains(string(raw), want) {
				t.Fatalf("collision output lacks %q:\n%s", want, raw)
			}
		}
	})

	// 59_fix_never_touches_lock (CP 1.5, D14): the stamp is missing only in
	// locked files, so fix --apply must refuse with T-FIX-LOCKED, change no
	// byte, and leave the lock valid.
	t.Run("59_fix_never_touches_lock", func(t *testing.T) {
		workDir := lockFixture(t, root, "59_fix_never_touches_lock")
		before := hashTree(t, workDir)
		out, err := exec.Command(bin, "fix", workDir, "--apply", "--image", image, "--json").Output()
		if err == nil {
			t.Fatalf("fix --apply on locked defects must fail:\n%s", out)
		}
		if !strings.Contains(string(out), "T-FIX-LOCKED") {
			t.Fatalf("T-FIX-LOCKED not reported:\n%s", out)
		}
		if after := hashTree(t, workDir); after != before {
			t.Fatalf("fix changed files under a locked contract")
		}
		m, err := contract.LoadManifest(workDir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(workDir, m)
		if err != nil {
			t.Fatal(err)
		}
		old, err := contract.LoadLock(workDir)
		if err != nil {
			t.Fatal(err)
		}
		if lf.LockDigest != old.LockDigest {
			t.Fatalf("lock no longer verifies after fix")
		}
	})

	// 60_fingerprint_repeat (CP 1.3): the same defect verified three times
	// unchanged. Run 2 marks the surviving findings repeat_of_attempt: 1;
	// run 3 trips the breaker (max_retries 2), whose message names them.
	t.Run("60_fingerprint_repeat", func(t *testing.T) {
		workDir := lockFixture(t, root, "60_fingerprint_repeat")
		verify := func() diag.Report {
			code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			if code == 0 {
				t.Fatalf("expected verify to fail:\n%s", raw)
			}
			return rep
		}
		first := verify()
		for _, d := range first.Diagnostics {
			if d.RepeatOfAttempt != 0 {
				t.Fatalf("run 1 must not mark repeats: %+v", d)
			}
		}
		second := verify()
		var repeatedFP string
		for _, d := range second.Diagnostics {
			if d.RepeatOfAttempt == 1 {
				repeatedFP = d.Fingerprint
				break
			}
		}
		if repeatedFP == "" {
			t.Fatalf("run 2: no diagnostic with repeat_of_attempt 1: %+v", second.Diagnostics)
		}
		third := verify()
		assertFinding(t, third, planted{"L0-circuit-breaker", "T-L0-CIRCUIT-BREAKER", "", 0, `^Retry budget exhausted \(2/2\)\. 6 of 6 findings repeated`})
		for _, d := range third.Diagnostics {
			if d.RuleID == "T-L0-CIRCUIT-BREAKER" {
				if !strings.Contains(d.Message, "repeated unchanged since attempt 1") || !strings.Contains(d.Message, repeatedFP) {
					t.Fatalf("breaker message does not name the repeated findings: %q (want %s)", d.Message, repeatedFP)
				}
			}
		}
	})

	// 01_vacuous_tests: contract red-phase check must fail
	t.Run("01_vacuous_tests", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "01_vacuous_tests"), workDir)
		code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected non-zero exit for vacuous tests")
		}
		assertFinding(t, rep, planted{"L0-red-phase", "T-L0-RED-PHASE-FAIL", "", 0, `against the unimplemented stub`})
	})

	// 02_contract_drift: lock contract, mutate test file, assert T-L0-CONTRACT-DRIFT
	t.Run("02_contract_drift", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "02_contract_drift"), workDir)
		code, _, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 {
			t.Fatalf("contract setup failed:\n%s", raw)
		}
		testFile := filepath.Join(workDir, "test_drift.c")
		if err := os.WriteFile(testFile, []byte("#include \"drift.h\"\nint main(void) { return 0; }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected verify to fail on contract drift")
		}
		assertFinding(t, rep, planted{"L0-contract-lock", "T-L0-CONTRACT-DRIFT", "", 0, `^locked test test_drift\.c modified`})
	})

	// 57_negprobe_tamper (CP 3.7): lock a slice with a negative probe, then
	// weaken the probe; verify must name it as contract drift.
	t.Run("57_negprobe_tamper", func(t *testing.T) {
		// The slice is already implemented, so it is locked directly (the
		// red phase only accepts stub sources), as the table fixtures are.
		workDir := lockFixture(t, root, "57_negprobe_tamper")
		lf, err := contract.LoadLock(workDir)
		if err != nil || lf.NegativeProbeHashes["stack-oob"] == "" {
			t.Fatalf("lock must pin probe stack-oob: %+v (%v)", lf, err)
		}
		probe := filepath.Join(workDir, "probe_stack_oob.c")
		if err := os.WriteFile(probe, []byte("#include \"np.h\"\nint main(void) { return 0; }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected verify to fail on a tampered negative probe")
		}
		assertFinding(t, rep, planted{"L0-contract-lock", "T-L0-CONTRACT-DRIFT", "", 0, `^locked negative_probe "stack-oob" modified`})
		for _, d := range rep.Diagnostics {
			if d.RuleID == "T-L0-CONTRACT-DRIFT" && !strings.Contains(d.Message, `"stack-oob"`) {
				t.Fatalf("drift must name the probe: %q", d.Message)
			}
		}
	})

	// 40_spill_divergence (CP 7.19): a pool whose minimum-cache instance
	// writes each evicted page to its neighbour's place in the spill file.
	// L4-spill must fail with T-L4-SPILL-DIVERGENCE naming the first
	// differing T_DIFF line of the minimum-cache run.
	t.Run("40_spill_divergence", func(t *testing.T) {
		workDir := mirrorSpillFixture(t, root, "negative/40_spill_divergence")
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected failure:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L4-spill", "T-L4-SPILL-DIVERGENCE", "spill_t_sd.c", 0, `^the minimum-cache run diverges .* at T_DIFF line 129:`})
		found := false
		for _, d := range rep.Diagnostics {
			if d.RuleID == "T-L4-SPILL-DIVERGENCE" && strings.HasPrefix(d.Message, "the minimum-cache run diverges from the all-resident run at T_DIFF line ") &&
				strings.Contains(d.Message, "all-resident `T_DIFF:") {
				found = true
			}
		}
		if !found {
			t.Fatalf("no divergence naming the minimum-cache run's first differing line: %+v", rep.Diagnostics)
		}
		for _, g := range rep.Gates {
			if g.Name != "L4-spill" && g.Status == diag.StatusFail {
				t.Errorf("only L4-spill may fail on the fixture; %s failed: %s", g.Name, g.Summary)
			}
		}
	})

	for _, tc := range negativeFixtures {
		t.Run(tc.dir, func(t *testing.T) {
			t.Parallel() // CP 8.27b: each fixture has its own directory
			workDir := negativeFixtureDir(t, bin, image, root, tc.dir, tc.gate)

			code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			if code == 0 || rep.Status == diag.StatusPass {
				t.Fatalf("expected failure for %s", tc.dir)
			}
			assertFinding(t, rep, plantedSites[tc.dir]...)
			if tc.dir == "131_thread_create_direct" || tc.dir == "132_thread_create_late" {
				// CP 9.13f: <pthread.h> belongs to core/t_os, so the include and
				// the three uses are findings of their own, on these lines.
				confined := map[int]bool{}
				if tc.dir == "131_thread_create_direct" {
					confined = map[int]bool{2: false, 12: false, 13: false, 16: false}
				}
				for _, d := range rep.Diagnostics {
					if _, ok := confined[d.Line]; ok && d.RuleID == "T-M25-OS-CONFINE" && d.Severity == "error" && d.File == "thread_create_direct.c" {
						confined[d.Line] = true
						continue
					}
					if d.Severity == "error" && d.RuleID != tc.ruleID {
						t.Errorf("unexpected additional failure: %+v", d)
					}
				}
				for line, seen := range confined {
					if !seen {
						t.Errorf("no T-M25-OS-CONFINE at thread_create_direct.c:%d", line)
					}
				}
			}
			if tc.dir == "109_abba_two_tus" {
				if rep.LockOrder == nil || len(rep.LockOrder.Edges) < 2 || len(rep.LockOrder.Cycles) < 1 {
					t.Fatalf("expected lock_order edges and cycle on report, got %+v", rep.LockOrder)
				}
			}
			if tc.dir == "128_stack_chain_freestanding" || tc.dir == "129_stack_chain_hosted" {
				if rep.Stack == nil || len(rep.Stack.ByEntry) == 0 {
					t.Fatalf("expected stack.by_entry on report, got %+v", rep.Stack)
				}
			}
			if tc.dir == "127_c11_atomics_on_tier0" {
				for _, d := range rep.Diagnostics {
					if d.RuleID == "T-L1-MISRA-12-6" || d.RuleID == "T-L1-MISRA-11-10" {
						t.Fatalf("unexpected atomic finding under portable C90: %+v", d)
					}
				}
			}
			if tc.dir == "134_cxx_bare_runtime" {
				// CP 9.13f: the linker's finding says how to include the C runtime.
				for _, d := range rep.Diagnostics {
					if d.RuleID == tc.ruleID && !strings.Contains(d.Hint, `extern "C" { #include "tartarus.h" }`) {
						t.Fatalf("the link finding does not name extern \"C\": %+v", d)
					}
				}
			}
			if tc.dir == "115_c11_on_tier0" {
				for _, d := range rep.Diagnostics {
					if strings.HasPrefix(d.RuleID, "T-L1-MISRA-22-") {
						t.Fatalf("Tier 0 portable slice must never emit C11 22.x finding, got %+v", d)
					}
				}
			}
			if strings.Contains(tc.dir, "_recursion_") {
				assertRecursionDiags(t, rep, tc.gate)
			}
			if tc.dir == "99_dos32_int_width" {
				// CP 6.12a: 16-bit passes, so the failure is the second (dos32) run's.
				for _, d := range rep.Diagnostics {
					if d.RuleID == tc.ruleID && (d.Provenance == nil || d.Provenance.Lane != "dos32") {
						t.Errorf("an assertion of another lane: %+v", d)
					}
				}
				for _, g := range rep.Gates {
					if g.Name == tc.gate && g.Summary != "32-bit DOS/32A assertion failed" {
						t.Fatalf("L2-dos summary %q, want the dos32 assertion", g.Summary)
					}
				}
			}
			if tc.dir == "35_u64_repr" {
				for _, d := range rep.Diagnostics {
					if d.RuleID == tc.ruleID && (d.File == "t_u64.h" || d.File == "test_urepr.c") {
						t.Fatalf("%s fired on API-only file %s:%d", tc.ruleID, d.File, d.Line)
					}
				}
			}
			if tc.dir == "33_size_budget" {
				var count int
				for _, d := range rep.Diagnostics {
					if d.RuleID == "T-L4-SIZE-BUDGET" {
						count++
						if !strings.Contains(d.Message, ".text: actual ") ||
							!strings.Contains(d.Message, "delta +1 bytes") || d.Fingerprint == "" {
							t.Fatalf("expected fingerprinted one-byte text excess: %+v", d)
						}
					} else if d.Severity == "error" {
						t.Fatalf("unexpected failure in the size fixture: %+v", d)
					}
				}
				if count != 1 {
					t.Fatalf("expected one lane to exceed its text budget, got %d", count)
				}
				var ram uint64
				for _, g := range rep.Gates {
					if g.Name == tc.gate {
						for _, size := range g.Sizes {
							if size.Lane == "leon3-bare" {
								ram = size.Regions["RAM"]
							}
						}
					}
				}
				if ram == 0 || ram > 16384 {
					t.Fatalf("expected a passing LEON3 RAM measurement, got %d", ram)
				}
			}
			if tc.dir == "62_leon3_trap_located" {
				// CP 2.3: the trap PC maps to the misaligned load, with a
				// 9-instruction excerpt around it.
				for _, d := range rep.Diagnostics {
					if d.RuleID == tc.ruleID && len(d.Related) < 9 {
						t.Fatalf("want >= 9 excerpt lines, got %d: %+v", len(d.Related), d.Related)
					}
				}
			}
			if tc.dir == "61_asan_located" { // CP 2.1: the frames come along
				for _, d := range rep.Diagnostics {
					if d.RuleID == tc.ruleID && len(d.Related) == 0 {
						t.Errorf("no frames: %+v", d)
					}
				}
			}
		})
	}
}

// TestNegProbeBlindE2E (CP 3.7): a negative probe that L4-asan-ubsan does
// not catch makes verify fail with T-L4-NEGPROBE-PASSED, the L4-negprobe gate
// reports the probe as blind, and the report still matches the v2 schema.
func TestAsmCheckPositiveE2E(t *testing.T) {
	// CP 7.19b: serial (never t.Parallel): asserts the hot assembly check takes under 1000 ms, a wall-time bound.
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "positive", "asm_inline"), workDir)
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lock); err != nil {
		t.Fatal(err)
	}
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L4-asm-check", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("hot inline fixture failed:\n%s", raw)
	}
	for _, gate := range rep.Gates {
		if gate.Name == "L4-asm-check" && gate.Status == diag.StatusPass &&
			gate.Summary == "hot functions checked: x86_64-gcc=1, i386-gcc=1, dos16=1, dos32=1, leon3-bare=1" {
			t.Logf("%s (%d ms)", gate.Summary, gate.DurationMs)
			if gate.DurationMs >= 1000 {
				t.Fatalf("hot assembly check took %d ms", gate.DurationMs)
			}
			return
		}
	}
	t.Fatalf("missing passing assembly check on every required lane:\n%s", raw)
}

func TestNegProbeBlindE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "71_negprobe_blind")
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected verify to fail for a blind negative probe:\n%s", raw)
	}
	assertFinding(t, rep, planted{"L4-negprobe", "T-L4-NEGPROBE-PASSED", "probe_stack_oob.c", 0, `"stack-oob" passed on L4-asan-ubsan`})
	var probe *diag.NegativeProbeRun
	for i := range rep.Gates {
		if rep.Gates[i].Name == "L4-negprobe" && len(rep.Gates[i].NegativeProbes) == 1 {
			probe = &rep.Gates[i].NegativeProbes[0]
		}
	}
	if probe == nil || probe.NegativeProbe != "stack-oob" || probe.Outcome != diag.ProbeBlind {
		t.Fatalf("want one blind probe stack-oob on L4-negprobe, got %+v", probe)
	}
	// The slice's own tests still pass: only the probe fails.
	for _, g := range rep.Gates {
		if g.Name == "L4-asan-ubsan" && g.Status != diag.StatusPass {
			t.Fatalf("L4-asan-ubsan itself must pass (the probe is not a test): %+v", g)
		}
	}
	validateAgainstSchema(t, filepath.Join(root, "schemas", "report.v2.json"), []byte(raw))
}

// TestNegProbeOKE2E (CP 3.7): the committed testdata/negprobe_ok slice
// verifies, and its stack out-of-bounds probe is caught as sanitizer.
func TestNegProbeOKE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, fixture(root, "testdata", "negprobe_ok"), workDir)
	// copyDir drops lock files; carry the committed lock over so the shipped
	// lock itself is what verifies.
	lock, err := os.ReadFile(fixture(root, "testdata", "negprobe_ok", contract.LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, contract.LockFilename), lock, 0644); err != nil {
		t.Fatal(err)
	}
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("negprobe_ok must pass verify:\n%s", raw)
	}
	found := false
	for _, g := range rep.Gates {
		if g.Name != "L4-negprobe" {
			continue
		}
		for _, p := range g.NegativeProbes {
			if p.NegativeProbe == "stack-oob" && p.Outcome == diag.ProbeCaught && p.FaultClass == diag.FaultSanitizer {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("want probe stack-oob caught as sanitizer on L4-negprobe:\n%s", raw)
	}
	validateAgainstSchema(t, filepath.Join(root, "schemas", "report.v2.json"), []byte(raw))
}

func TestCircuitBreakerE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "03_recursion"), workDir)

	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	m.MaxRetries = 2
	mData, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(workDir, contract.ManifestFilename), mData, 0644); err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt <= 2; attempt++ {
		code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status != diag.StatusFail {
			t.Fatalf("attempt %d expected StatusFail, got %s", attempt, rep.Status)
		}
	}

	// 3rd call must trigger abort_and_escalate without running container
	code, rep, _ := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status != diag.StatusAbortAndEscalate {
		t.Fatalf("expected StatusAbortAndEscalate, got %s", rep.Status)
	}
	assertFinding(t, rep, planted{"L0-circuit-breaker", "T-L0-CIRCUIT-BREAKER", "", 0, `^Retry budget exhausted \(2/2\)`})
	if !strings.Contains(rep.Diagnostics[0].Message, "Retry budget exhausted") {
		t.Fatalf("unexpected circuit breaker message: %s", rep.Diagnostics[0].Message)
	}
}

func TestDOS32BitFallbackAndSetupMSVCGuardE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("dos_32bit_fallback", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "dos_32bit_fallback"), workDir)
		m, err := contract.LoadManifest(workDir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(workDir, m)
		if err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteLock(workDir, lf); err != nil {
			t.Fatal(err)
		}

		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("expected dos_32bit_fallback pass, got code=%d:\n%s", code, raw)
		}
		foundFallback := false
		for _, g := range rep.Gates {
			if g.Name == "L2-dos" && g.Status == diag.StatusPass && strings.Contains(g.Summary, "32-bit extended fallback") {
				foundFallback = true
				break
			}
		}
		if !foundFallback {
			t.Fatalf("expected L2-dos to report 32-bit extended fallback:\n%s", raw)
		}
	})

	t.Run("setup_msvc_requires_eula", func(t *testing.T) {
		cmd := exec.Command(bin, "setup-msvc")
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero exit when --accept-ms-eula is omitted")
		}
		if !strings.Contains(string(out), "--accept-ms-eula") {
			t.Fatalf("expected EULA prompt in stderr/stdout, got: %s", string(out))
		}
	})
}

func TestTriageMixedRepoE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	// CP 7.15a: on a copy, so triage never writes into the repo tree.
	repoDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "26_triage_mixed_repo"), repoDir)

	cmd := exec.Command(bin, "triage", repoDir, "--image", image, "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("tartarus triage failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	var tr gates.TriageReport
	if err := json.Unmarshal(stdout.Bytes(), &tr); err != nil {
		t.Fatalf("parse triage json: %v\n%s", err, stdout.String())
	}
	if tr.Status != diag.StatusPass || tr.Summary.TotalFiles != 7 {
		t.Fatalf("unexpected triage summary: %+v", tr.Summary)
	}

	got := make(map[string]gates.TriageFileEntry, len(tr.Files))
	for _, f := range tr.Files {
		got[f.Path] = f
	}
	wantTriage := map[string]struct {
		tier   uint32
		triage string
	}{
		"tier0_math.h":     {0, "tartarus_core"},
		"tier0_math.c":     {0, "tartarus_core"},
		"tier1a_buf.c":     {1, "extract_core"},
		"tier1b_fast.c":    {2, "extract_core"},
		"tier1c_net.c":     {3, "extract_core"},
		"tier2_iconv.c":    {4, "foreign_quarantine"},
		"tier2_bridge.cpp": {4, "tartarus_core"}, // CP 4.6d: a cxx17_strict slice
	}
	for path, exp := range wantTriage {
		f, ok := got[path]
		if !ok {
			t.Fatalf("missing file %s in triage output", path)
		}
		if f.Tier != exp.tier || f.Triage != exp.triage {
			t.Fatalf("file %s got tier=%d triage=%q, want tier=%d triage=%q",
				path, f.Tier, f.Triage, exp.tier, exp.triage)
		}
	}
	if got["tier2_bridge.cpp"].Compliance != contract.ComplianceCxx17Strict || got["tier2_iconv.c"].Compliance != "" {
		t.Fatalf("triage proposes %q for the C++ file and %q for the C one", got["tier2_bridge.cpp"].Compliance, got["tier2_iconv.c"].Compliance)
	}
	// CP 9.13d: the C++ file has a count of its own, outside the quarantine.
	want := gates.TriageSummary{TotalFiles: 7, Tier0Core: 2, Tier1AMod: 1, Tier1BGNU: 1, Tier1CMix: 1, CxxStrict: 1, Tier2Quar: 1}
	if got["tier2_bridge.cpp"].TierName != "C++" || tr.Summary != want {
		t.Fatalf("triage counts %+v, tier name %q for the C++ file", tr.Summary, got["tier2_bridge.cpp"].TierName)
	}
	if len(got["tier0_math.c"].RewriteChecklist) != 0 {
		t.Fatalf("false positive checklist items on Tier 0 comment/string traps: %v", got["tier0_math.c"].RewriteChecklist)
	}
	if len(got["tier1a_buf.c"].RewriteChecklist) < 3 {
		t.Fatalf("expected C99 rewrite checklist on tier1a_buf.c, got %v", got["tier1a_buf.c"].RewriteChecklist)
	}

	// CP 9.13d: the recorded report of a small C project (CP 4.8), which no
	// test read: a new field changed it unseen.
	makeDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "compdb_make"), makeDir)
	golden, err := os.ReadFile(filepath.Join(root, "testdata", "compdb_make", "triage.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "triage", makeDir, "--image", image, "--json").Output(); err != nil || !bytes.Equal(out, golden) {
		t.Fatalf("triage of testdata/compdb_make is not its triage.golden.json (%v):\n%s", err, out)
	}
}

func TestRatchetLifecycleE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	// 1. Greenfield rejection
	t.Run("greenfield_rejected", func(t *testing.T) {
		gDir := t.TempDir()
		copyDir(t, fixture(root, "examples", "ringbuf"), gDir)
		code, rep, _ := runTartarusJSON(t, bin, "ratchet", "init", gDir, "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected ratchet init to reject greenfield slice")
		}
		assertFinding(t, rep, planted{"L1-ratchet", "T-RATCHET-GREENFIELD-FORBIDDEN", "", 0, `forbidden on greenfield slices`})
	})

	// 2. Hard safety floor rejects unsafe baseline (ASan heap/ubsan error)
	t.Run("hard_safety_floor", func(t *testing.T) {
		unsafeDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "25_ratchet_regression"), unsafeDir)
		m, err := contract.LoadManifest(unsafeDir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(unsafeDir, m)
		if err != nil {
			t.Fatal(err)
		}
		_ = contract.WriteLock(unsafeDir, lf)

		badSrc := `#include "ratch.h"
t_u32 ratch_step_a(t_u32 x) {
    t_u32 arr[2] = {10UL, 20UL};
    volatile size_t idx = (x > 0UL) ? 4U : 0U;
    return arr[idx];
}
t_u32 ratch_step_b(t_u32 x) { return x + 110UL; }
`
		if err := os.WriteFile(filepath.Join(unsafeDir, "ratch.c"), []byte(badSrc), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runTartarusJSON(t, bin, "ratchet", "init", unsafeDir, "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected hard floor rejection for ASan bug")
		}
		assertFinding(t, rep, planted{"L4-asan-ubsan", "T-RATCHET-UNSAFE-BASELINE", "ratch.c", 5, `index 4 out of bounds`})
	})

	// 3. Full shrink-only lifecycle: init -> baselined verify -> regression fail -> auto-shrink -> delete-and-reinit blocked
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "25_ratchet_regression"), workDir)
	ratchPath := filepath.Join(workDir, "ratch.c")
	origSrc, err := os.ReadFile(ratchPath)
	if err != nil {
		t.Fatal(err)
	}

	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("ratchet fixture contract phase failed:\n%s", raw)
	}

	// Verify without ratchet MUST fail with 2 L1-tartarus-lint findings
	code, rep, _ = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected unratcheted verify to fail")
	}
	assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-ASSERT-DENSITY", "ratch.c", 4, `'ratch_step_a'`}, planted{"L1-tartarus-lint", "T-L1-ASSERT-DENSITY", "ratch.c", 24, `'ratch_step_b'`})

	// Initialize ratchet baseline -> TotalDebt == 2
	code, rep, raw = runTartarusJSON(t, bin, "ratchet", "init", workDir, "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass || rep.Ratchet == nil || rep.Ratchet.BaselineAfter != 2 {
		t.Fatalf("expected ratchet init debt=2, got code=%d:\n%s", code, raw)
	}

	// Verify with ratchet -> PASS
	code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass || rep.Ratchet == nil || rep.Ratchet.BaselineAfter != 2 {
		t.Fatalf("expected ratcheted verify pass, got code=%d:\n%s", code, raw)
	}

	// Regression: add a function-like macro -> MUST FAIL T-RATCHET-REGRESSION
	regSrc := "#define BAD_ADD(a, b) ((a) + (b))\n" + string(origSrc)
	if err := os.WriteFile(ratchPath, []byte(regSrc), 0644); err != nil {
		t.Fatal(err)
	}
	code, rep, _ = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected ratchet regression to fail")
	}
	assertFinding(t, rep, planted{"L1-tartarus-lint", "T-RATCHET-REGRESSION", "ratch.c", 1, `T-L1-NO-FN-MACRO in ratch\.c: 1 > baselined 0 .*'BAD_ADD'`})

	// Fix one function (add t_assert in ratch_step_a) -> PASS & auto-shrink 2 -> 1
	fixedOne := strings.Replace(string(origSrc), "    acc = x;\n", "    t_assert(x <= 1000UL);\n    acc = x;\n", 1)
	if err := os.WriteFile(ratchPath, []byte(fixedOne), 0644); err != nil {
		t.Fatal(err)
	}
	code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass || rep.Ratchet == nil || rep.Ratchet.BaselineAfter != 1 || rep.Ratchet.ShrunkBy != 1 {
		t.Fatalf("expected auto-shrink 2->1, got code=%d:\n%s", code, raw)
	}

	// Anti-gaming: delete .tartarus-ratchet.json, restore old 2-debt code, try ratchet init -> MUST FAIL T-RATCHET-INFLATE-FORBIDDEN
	_ = os.Remove(filepath.Join(workDir, contract.RatchetFilename))
	if err := os.WriteFile(ratchPath, origSrc, 0644); err != nil {
		t.Fatal(err)
	}
	code, rep, _ = runTartarusJSON(t, bin, "ratchet", "init", workDir, "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected delete-and-reinit inflation attempt to fail")
	}
	assertFinding(t, rep, planted{"L1-ratchet", "T-RATCHET-INFLATE-FORBIDDEN", "", 0, `^Computed debt \(2\) exceeds recorded monotonic ratchet floor \(1\)`})
}

func TestV020FeaturesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, _ := requireE2E(t)

	t.Run("fast_and_zero_clobber_amend", func(t *testing.T) {
		workDir := filepath.Join(t.TempDir(), "fast_demo")
		cmd := exec.Command(bin, "init", workDir, "--name", "fdemo", "--env", "freestanding", "--concurrency", "pure", "--memory", "no_alloc")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("tartarus init failed: %v\n%s", err, string(out))
		}

		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("contract lock failed:\n%s", raw)
		}

		goodImpl := `/* @tartarus-file version=0.2.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fdemo.h"

t_bool fdemo_ready(t_u32 value)
{
    t_assert(value <= (t_u32)1000U);
    return (value > (t_u32)0U) ? T_TRUE : T_FALSE;
}
`
		srcPath := filepath.Join(workDir, "fdemo.c")
		if err := os.WriteFile(srcPath, []byte(goodImpl), 0644); err != nil {
			t.Fatal(err)
		}

		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass || rep.Attempt != 0 {
			t.Fatalf("expected fast verify pass with attempt=0, got code=%d:\n%s", code, raw)
		}
		foundFastGate := false
		for _, g := range rep.Gates {
			if g.Name == "L0-fast-mode" && g.Status == diag.StatusPass {
				foundFastGate = true
				break
			}
		}
		if !foundFastGate {
			t.Fatalf("expected L0-fast-mode gate in fast verify report:\n%s", raw)
		}

		longLine := goodImpl + "/* " + strings.Repeat("x", 104) + " */\n"
		if err := os.WriteFile(srcPath, []byte(longLine), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass || rep.Attempt != 0 {
			t.Fatalf("expected fast verify fail with attempt=0 untouched, got code=%d:\n%s", code, raw)
		}
		assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-LINE-LEN", "fdemo.c", 9, `\(110 columns\)`})

		if err := os.WriteFile(srcPath, []byte(goodImpl), 0644); err != nil {
			t.Fatal(err)
		}

		// Zero-clobber amend: update test without overwriting real fdemo.c
		amendedTest := `/* @tartarus-file version=0.2.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fdemo.h"

int main(void)
{
    if (fdemo_ready((t_u32)1U) != T_TRUE) {
        return 1;
    }
    if (fdemo_ready((t_u32)0U) != T_FALSE) {
        return 2;
    }
    t_emit_u32("ready", (t_u32)1U);
    return 0;
}
`
		testPath := filepath.Join(workDir, "test_fdemo.c")
		if err := os.WriteFile(testPath, []byte(amendedTest), 0644); err != nil {
			t.Fatal(err)
		}
		// CP 8.21d: amend before Layer 1 has passed on these bytes is refused.
		code, rep, raw = runTartarusJSON(t, bin, "amend", workDir, "--reason", "Add zero input boundary check", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected amend to refuse before an L1 pass:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L0-amend-guard", "T-AMEND-L1-FIRST", "", 0, `no passing Layer 1 result`})
		// check --fast on the drifted contract fails on the lock but runs and
		// caches Layer 1, which the amendment then finds.
		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected fast verify to report the contract drift:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L0-contract-lock", "T-L0-CONTRACT-DRIFT", "", 0, `^locked test test_fdemo\.c modified`})
		code, rep, raw = runTartarusJSON(t, bin, "amend", workDir, "--reason", "Add zero input boundary check", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass || rep.Amendments != 1 {
			t.Fatalf("expected zero-clobber amend pass (amendments=1), got code=%d:\n%s", code, raw)
		}

		// Vacuous amend MUST be rejected
		vacuousTest := `/* @tartarus-file version=0.2.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fdemo.h"

int main(void)
{
    return 0;
}
`
		if err := os.WriteFile(testPath, []byte(vacuousTest), 0644); err != nil {
			t.Fatal(err)
		}
		// CP 8.21d: a test that never calls the API fails Layer 1
		// (T-L1-API-TESTED), so amend refuses it before the vacuity check.
		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected fast verify to fail an API-free test:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-API-TESTED", "fdemo.h", 8, `'fdemo_ready' is never called`})
		code, rep, _ = runTartarusJSON(t, bin, "amend", workDir, "--reason", "Should reject vacuous test", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected vacuous amend attempt to fail")
		}
		assertFinding(t, rep, planted{"L0-amend-guard", "T-AMEND-L1-FIRST", "", 0, `no passing Layer 1 result`})

		// A test that calls the API and checks nothing passes Layer 1, so
		// the amendment reaches the vacuity check, which rejects it.
		vacuousCallTest := `/* @tartarus-file version=0.2.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fdemo.h"

int main(void)
{
    (void)fdemo_ready((t_u32)1U);
    return 0;
}
`
		if err := os.WriteFile(testPath, []byte(vacuousCallTest), 0644); err != nil {
			t.Fatal(err)
		}
		_, _, _ = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
		code, rep, raw = runTartarusJSON(t, bin, "amend", workDir, "--reason", "Should reject vacuous test", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected vacuous amend attempt to fail:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L0-amend-nonvacuous", "T-L0-AMEND-VACUOUS", "test_fdemo.c", 0, `appears vacuous`})

		if err := os.WriteFile(testPath, []byte(amendedTest), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass || len(rep.Gates) != 29 {
			t.Fatalf("expected full 29-gate verify pass after zero-clobber amend:\n%s", raw)
		}
	})

	t.Run("audited_wrapping_primitives", func(t *testing.T) {
		workDir := t.TempDir()
		files := map[string]string{
			"tartarus.json": `{
  "schema_version": 1,
  "tartarus_version": "` + version.Number + `",
  "name": "wraptest",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "E2E test for audited wrapping arithmetic and rotation primitives",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "wraptest.h",
  "sources": ["wraptest.c"],
  "tests": ["test_wraptest.c"],
  "formal_harnesses": ["formal_wraptest.c"],
  "cbmc_unwind": 4,
  "unverified_boundary": "none"
}
`,
			"wraptest.h": `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#ifndef WRAPTEST_H
#define WRAPTEST_H

#include "tartarus.h"

/* Add a + b modulo 2^32 and rotate left by rot bits. */
t_u32 wraptest_step(t_u32 a, t_u32 b, t_u32 rot);

#endif /* WRAPTEST_H */
`,
			"wraptest.c": `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "wraptest.h"

t_u32 wraptest_step(t_u32 a, t_u32 b, t_u32 rot)
{
    (void)a;
    (void)b;
    (void)rot;
    return (t_u32)0U;
}
`,
			"test_wraptest.c": `/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "wraptest.h"

int main(void)
{
    t_u32 s = t_wrap_add_u32((t_u32)0xFFFFFFFFUL, (t_u32)1U);
    t_u32 d = t_wrap_sub_u32((t_u32)0U, (t_u32)1U);
    t_u32 p = t_wrap_mul_u32((t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL);
    t_u32 rl = t_rotl_u32((t_u32)0x80000001UL, (t_u32)1U);
    t_u32 rr = t_rotr_u32((t_u32)0x00000003UL, (t_u32)1U);
    t_u32 mx = wraptest_step((t_u32)0xFFFFFFF0UL, (t_u32)0x30U, (t_u32)4U);

    t_emit_u32("add", s);
    t_emit_u32("sub", d);
    t_emit_u32("mul", p);
    t_emit_u32("rotl", rl);
    t_emit_u32("rotr", rr);
    t_emit_u32("mix", mx);
    if ((s != (t_u32)0U) || (d != (t_u32)0xFFFFFFFFUL) || (p != (t_u32)1U) ||
        (rl != (t_u32)3U) || (rr != (t_u32)0x80000001UL) || (mx != (t_u32)0x00000200UL)) {
        return 1;
    }
    return 0;
}
`,
			"formal_wraptest.c": `/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "wraptest.h"

int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_u32 sum = t_wrap_add_u32(a, b);

    t_assert(t_wrap_sub_u32(sum, b) == a);
    t_assert(t_rotr_u32(t_rotl_u32(a, n), n) == a);
    t_assert(t_wrap_mul_u32(a, (t_u32)1U) == a);
    t_assert(wraptest_step(a, b, n) == t_rotl_u32(sum, n));
    return 0;
}
`,
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(workDir, name), []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("contract lock failed on wraptest stub:\n%s", raw)
		}

		realImpl := `/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "wraptest.h"

t_u32 wraptest_step(t_u32 a, t_u32 b, t_u32 rot)
{
    t_u32 sum = t_wrap_add_u32(a, b);
    return t_rotl_u32(sum, rot);
}
`
		if err := os.WriteFile(filepath.Join(workDir, "wraptest.c"), []byte(realImpl), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass || len(rep.Gates) != 29 {
			t.Fatalf("wraptest full 29-gate verify failed (gates=%d):\n%s", len(rep.Gates), raw)
		}
	})
}

func TestV030FeaturesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("multidep_t_lock_verify", func(t *testing.T) {
		base := cleanRoomCoreDir(t, root)
		for _, s := range []string{"t_json", "t_sha256", "t_lock"} {
			copyDir(t, fixture(root, "core", s), filepath.Join(base, s))
			lockBytes, err := os.ReadFile(fixture(root, "core", s, contract.LockFilename))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, s, contract.LockFilename), lockBytes, 0644); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(base, s, contract.StateFilename))
		}
		code, rep, raw := runTartarusJSON(t, bin, "check", filepath.Join(base, "t_lock"), "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass || len(rep.Gates) != 29 {
			t.Fatalf("t_lock multi-dep 29-gate verify failed (gates=%d):\n%s", len(rep.Gates), raw)
		}
		foundCoreLock := false
		foundCov := false
		for _, g := range rep.Gates {
			if g.Name == "L0-core-lock-verify" && g.Status == diag.StatusPass {
				foundCoreLock = true
			}
			if g.Name == "L4-coverage" && g.Status == diag.StatusPass {
				foundCov = true
			}
		}
		if !foundCoreLock || !foundCov {
			t.Fatalf("expected L0-core-lock-verify and L4-coverage pass:\n%s", raw)
		}
	})

	t.Run("dep_unlocked_and_drift", func(t *testing.T) {
		base := cleanRoomCoreDir(t, root)
		for _, s := range []string{"t_json", "t_sha256", "t_lock"} {
			copyDir(t, fixture(root, "core", s), filepath.Join(base, s))
			lockBytes, err := os.ReadFile(fixture(root, "core", s, contract.LockFilename))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, s, contract.LockFilename), lockBytes, 0644); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(base, s, contract.StateFilename))
		}
		lockDir := filepath.Join(base, "t_lock")
		jsonHdr := filepath.Join(base, "t_json", "t_json.h")
		jsonLock := filepath.Join(base, "t_json", contract.LockFilename)
		origHdr, err := os.ReadFile(jsonHdr)
		if err != nil {
			t.Fatal(err)
		}

		// Tamper with dep header -> T-L0-DEP-DRIFT
		if err := os.WriteFile(jsonHdr, append(origHdr, []byte("\n/* drift */\n")...), 0644); err != nil {
			t.Fatal(err)
		}
		code, rep, _ := runTartarusJSON(t, bin, "check", lockDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected T-L0-DEP-DRIFT failure")
		}
		assertFinding(t, rep, planted{"L0-deps", "T-L0-DEP-DRIFT", "", 0, `^dependency "t_json" .* header t_json\.h modified`})

		// Remove dep lockfile -> T-L0-DEP-UNLOCKED
		if err := os.Remove(jsonLock); err != nil {
			t.Fatal(err)
		}
		code, rep, _ = runTartarusJSON(t, bin, "check", lockDir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("expected T-L0-DEP-UNLOCKED failure")
		}
		assertFinding(t, rep, planted{"L0-deps", "T-L0-DEP-UNLOCKED", "", 0, `^dependency "t_json" .* missing \.tartarus-lock\.json`})
	})

	t.Run("v030_contract_quality_and_coverage_gates", func(t *testing.T) {
		makeSlice := func(mode, hdr, src, tst string) string {
			dir := t.TempDir()
			manifest := fmt.Sprintf(`{
  "schema_version": 1,
  "tartarus_version": "`+version.Number+`",
  "name": "qdemo",
  "mode": %q,
  "triage": "tartarus_core",
  "purpose": "`+version.Tag+` contract quality negative fixture",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "qdemo.h",
  "sources": ["qdemo.c"],
  "tests": ["test_qdemo.c"],
  "unverified_boundary": "none"
}
`, mode)
			for n, c := range map[string]string{
				"tartarus.json": manifest,
				"qdemo.h":       hdr,
				"qdemo.c":       src,
				"test_qdemo.c":  tst,
			} {
				if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0644); err != nil {
					t.Fatal(err)
				}
			}
			m, err := contract.LoadManifest(dir)
			if err != nil {
				t.Fatal(err)
			}
			lf, err := contract.ComputeLock(dir, m)
			if err != nil {
				t.Fatal(err)
			}
			if err := contract.WriteLock(dir, lf); err != nil {
				t.Fatal(err)
			}
			return dir
		}

		// 1. Missing doc comment -> T-L1-PUBLIC-DOC
		d1 := makeSlice("greenfield",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#ifndef Q_H\n#define Q_H\n#include \"tartarus.h\"\nt_u32 qdemo_ok(t_u32 x);\n#endif\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nt_u32 qdemo_ok(t_u32 x) { return x + (t_u32)1U; }\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nint main(void) { return (qdemo_ok((t_u32)1U) == (t_u32)2U) ? 0 : 1; }\n",
		)
		code, rep, _ := runTartarusJSON(t, bin, "check", d1, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected T-L1-PUBLIC-DOC failure")
		}
		assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-PUBLIC-DOC", "qdemo.h", 5, `'qdemo_ok' lacks`})

		// 2. Greenfield unprefixed exported function -> T-L1-API-PREFIX
		d2 := makeSlice("greenfield",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#ifndef Q_H\n#define Q_H\n#include \"tartarus.h\"\n/* Add one. */\nt_u32 bad_fn(t_u32 x);\n#endif\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nt_u32 bad_fn(t_u32 x) { return x + (t_u32)1U; }\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nint main(void) { return (bad_fn((t_u32)1U) == (t_u32)2U) ? 0 : 1; }\n",
		)
		code, rep, _ = runTartarusJSON(t, bin, "check", d2, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected T-L1-API-PREFIX failure")
		}
		assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-API-PREFIX", "qdemo.h", 6, `'bad_fn' must use`})

		// 3. Exported function never called in tests -> T-L1-API-TESTED
		d3 := makeSlice("greenfield",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#ifndef Q_H\n#define Q_H\n#include \"tartarus.h\"\n/* Add one. */\nt_u32 qdemo_ok(t_u32 x);\n/* Unused API. */\nt_u32 qdemo_unused(t_u32 x);\n#endif\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nt_u32 qdemo_ok(t_u32 x) { return x + (t_u32)1U; }\nt_u32 qdemo_unused(t_u32 x) { return x; }\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nint main(void) { return (qdemo_ok((t_u32)1U) == (t_u32)2U) ? 0 : 1; }\n",
		)
		code, rep, _ = runTartarusJSON(t, bin, "check", d3, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected T-L1-API-TESTED failure")
		}
		assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-API-TESTED", "qdemo.h", 8, `'qdemo_unused' is never called`})

		// 4. Low line coverage (<85%) -> T-L4-COVERAGE-LINE
		d4 := makeSlice("greenfield",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#ifndef Q_H\n#define Q_H\n#include \"tartarus.h\"\n/* Branching step. */\nt_u32 qdemo_step(t_u32 x);\n#endif\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nt_u32 qdemo_step(t_u32 x)\n{\n    if (x == (t_u32)1U) {\n        return (t_u32)10U;\n    }\n    if (x == (t_u32)2U) {\n        return (t_u32)20U;\n    }\n    if (x == (t_u32)3U) {\n        return (t_u32)30U;\n    }\n    if (x == (t_u32)4U) {\n        return (t_u32)40U;\n    }\n    if (x == (t_u32)5U) {\n        return (t_u32)50U;\n    }\n    return (t_u32)0U;\n}\n",
			"/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */\n#include \"qdemo.h\"\nint main(void) { t_emit_u32(\"step\", qdemo_step((t_u32)1U)); return (qdemo_step((t_u32)1U) == (t_u32)10U) ? 0 : 1; }\n",
		)
		code, rep, _ = runTartarusJSON(t, bin, "check", d4, "--phase", "verify", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected T-L4-COVERAGE-LINE failure")
		}
		assertFinding(t, rep, planted{"L4-coverage", "T-L4-COVERAGE-LINE", "", 0, `^Line coverage 4/18 .*qdemo\.c`})
	})

	t.Run("standalone_export_and_multi_lib_link", func(t *testing.T) {
		outBase := t.TempDir()
		for _, s := range []string{"t_json", "t_sha256", "t_lock"} {
			expDir := filepath.Join(outBase, s)
			cmd := exec.Command(bin, "export", filepath.Join(root, "core", s), "--out", expDir, "--json")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("export %s failed: %v\n%s", s, err, string(out))
			}
		}
		// Compile and link all 3 amalgamated libraries together -> zero symbol collisions!
		driver := `#include <stdio.h>
#include "t_json/t_json.h"
#include "t_sha256/t_sha256.h"
#include "t_lock/t_lock.h"

int main(void) {
    t_u8 dig[32];
    char hex[65];
    t_json_parser_t p;
    t_json_tok_t toks[8];
    t_u32 count = 0U;
    const t_u8 js[] = "{\"a\":1}";
    if (t_sha256_hash((const t_u8 *)"abc", 3U, dig) != T_SHA256_OK) return 1;
    if (t_sha256_to_hex(dig, hex, 65U, NULL) != T_SHA256_OK) return 2;
    if (t_json_init(&p) != T_JSON_OK) return 5;
    if (t_json_parse(&p, js, 7U, toks, 8U, &count) != T_JSON_OK || count != 3U) return 3;
    if (t_lock_is_hex64(hex, 64U) != T_TRUE) return 4;
    return 0;
}
`
		driverPath := filepath.Join(outBase, "driver.c")
		if err := os.WriteFile(driverPath, []byte(driver), 0644); err != nil {
			t.Fatal(err)
		}
		binOut := filepath.Join(outBase, "multi_link")
		gcc := exec.Command("gcc", "-std=c89", "-Wall", "-Wextra", "-Werror", "-I"+outBase,
			driverPath,
			filepath.Join(outBase, "t_json", "t_json.c"),
			filepath.Join(outBase, "t_sha256", "t_sha256.c"),
			filepath.Join(outBase, "t_lock", "t_lock.c"),
			"-o", binOut)
		if out, err := gcc.CombinedOutput(); err != nil {
			t.Fatalf("multi-lib C89 link failed: %v\n%s", err, string(out))
		}
		if out, err := exec.Command(binOut).CombinedOutput(); err != nil {
			t.Fatalf("multi-lib binary failed: %v\n%s", err, string(out))
		}

		// Modular export smoke check
		modDir := filepath.Join(outBase, "t_lock_mod")
		cmd := exec.Command(bin, "export", filepath.Join(root, "core", "t_lock"), "--out", modDir, "--modular", "--json")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("modular export failed: %v\n%s", err, string(out))
		}
	})

	t.Run("built_in_teacher_cli", func(t *testing.T) {
		for _, args := range [][]string{
			{"guide"},
			{"guide", "--json"},
			{"explain", "T-L1-PUBLIC-DOC"},
			{"explain", "T-L1-PUBLIC-DOC", "--json"},
			{"explain", "--list"},
		} {
			out, err := exec.Command(bin, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("tartarus %v failed: %v\n%s", args, err, string(out))
			}
		}
	})
}

// TestTartarusCoreFullDisk (CP 0.11) runs the image's tartarus-core with
// stdout redirected to /dev/full inside the container and requires exit code
// 2: every putchar/fwrite return is checked and stdout is flushed before exit.
// The cscan input is fixture 66, which shows the pre-fix unchecked-write shape
// (no v0.4.0 gate flags it; Rule 17.7 checking lands in M8).
func TestTartarusCoreFullDisk(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	_, imageName, repoRoot := requireE2E(t)

	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "ref.txt"), []byte("T_DIFF:x=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(repoRoot, "testdata", "negative", "66_unchecked_write", "unchecked_write.c")
	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture 66: %v", err)
	}
	if err := os.WriteFile(filepath.Join(work, "in.c"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(work, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		cmd  string
	}{
		{"diff", "tartarus-core diff 0 /w/ref.txt 0 /w/ref.txt"},
		{"cscan", "tartarus-core cscan /w/in.c"},
		{"sha256", "tartarus-core sha256 /w/ref.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := func(redirect string) (int, string) {
				defer acquireSlot(t)() // CP 7.19b: the run's sandbox cap
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				args := append(docker.ContainerRunArgs(),
					"--network=none", "--read-only", "--cpus=1", "--memory=256m", "--pids-limit=32",
					"--entrypoint", "/bin/sh",
					"-v", work+":/w:ro", imageName,
					"-c", tc.cmd+" "+redirect)
				cmd := exec.CommandContext(ctx, "docker", args...)
				out, err := cmd.CombinedOutput()
				if err == nil {
					return 0, string(out)
				}
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					return ee.ExitCode(), string(out)
				}
				t.Fatalf("docker run: %v\n%s", err, out)
				return -1, ""
			}
			if code, out := run(">/dev/null"); code != 0 {
				t.Fatalf("%s to /dev/null: exit %d, want 0\n%s", tc.cmd, code, out)
			}
			code, out := run(">/dev/full")
			if code != 2 {
				t.Fatalf("%s to /dev/full: exit %d, want 2\n%s", tc.cmd, code, out)
			}
			if !strings.Contains(out, "write to stdout failed") {
				t.Fatalf("%s to /dev/full: missing write-failure message\n%s", tc.cmd, out)
			}
		})
	}
}

// validateAgainstSchema checks one `--json` document against
// schemas/report.v2.json with the stdlib validator in internal/diag.
func validateAgainstSchema(t *testing.T, schemaPath string, doc []byte) {
	t.Helper()
	root, err := diag.LoadSchemaFile(schemaPath)
	if err != nil {
		t.Fatalf("load schema: %v", err)
	}
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, doc)
	}
	if errs := diag.ValidateJSON(root, v); len(errs) > 0 {
		t.Fatalf("report does not match %s:\n  %s", schemaPath, strings.Join(errs, "\n  "))
	}
	// CP 3.6: every diagnostic, error or not, carries a class from the set.
	if top, ok := v.(map[string]any); ok {
		ds, _ := top["diagnostics"].([]any)
		for i, d := range ds {
			dm, _ := d.(map[string]any)
			if c, _ := dm["fault_class"].(string); !diag.ValidFaultClass(c) {
				t.Fatalf("diagnostics[%d] (%v) has fault_class %q", i, dm["rule_id"], c)
			}
		}
	}
	m, ok := v.(map[string]any)
	if !ok || m["report_schema"] != float64(diag.ReportSchemaVersion) {
		t.Fatalf("report_schema is not %d", diag.ReportSchemaVersion)
	}
	// CP 1.7: every failed verify gate the runner produced carries a repro.
	if m["phase"] == diag.PhaseVerify {
		gs, _ := m["gates"].([]any)
		for _, gv := range gs {
			g, _ := gv.(map[string]any)
			name, _ := g["name"].(string)
			if g["status"] == diag.StatusFail && gates.IsVerifyGate(name) {
				if r, _ := g["repro"].(string); r == "" {
					t.Fatalf("failed gate %s has no repro", name)
				}
			}
		}
	}
}

// TestReproOnEveryFailedGateE2E (CP 1.7): fixture 03's failing L1 gate
// carries a repro; running it (plus --json) fails with the same rule, and
// neither the repro nor --only consumes a retry.
func TestReproOnEveryFailedGateE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "03_recursion")
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected 03 to fail")
	}
	repro := ""
	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail && gates.IsVerifyGate(g.Name) && g.Repro == "" {
			t.Fatalf("failed gate %s has no repro:\n%s", g.Name, raw)
		}
		if g.Name == "L1-tartarus-lint" {
			repro = g.Repro
		}
	}
	if repro == "" {
		t.Fatalf("L1-tartarus-lint did not fail with a repro:\n%s", raw)
	}
	before, err := contract.LoadState(workDir)
	if err != nil {
		t.Fatal(err)
	}
	// CP 7.19b: the printed repro names the real binary, not the slot
	// wrapper, so it takes its sandbox slot here.
	release := acquireProcessSlot(t)
	out, err := exec.Command("sh", "-c", repro+" --json").Output()
	release()
	if err == nil {
		t.Fatalf("repro %q passed; expected the same failure", repro)
	}
	var rr diag.Report
	if err := json.Unmarshal(out, &rr); err != nil {
		t.Fatalf("repro output is not a report: %v\n%s", err, out)
	}
	assertFinding(t, rr, planted{"L1-tartarus-lint", "T-L1-NO-RECURSION", "rec.h", 6, `'rec_sum'`})
	if len(rr.Gates) > 2 {
		t.Fatalf("--only ran more than the gate and its setup: %+v", rr.Gates)
	}
	after, err := contract.LoadState(workDir)
	if err != nil {
		t.Fatal(err)
	}
	if after.Attempts != before.Attempts {
		t.Fatalf("repro consumed a retry: attempts %d -> %d", before.Attempts, after.Attempts)
	}
}

// TestReportSchemaE2E (CP 1.1) validates the `--json` report of all 30
// negative fixtures 01-30 (01, 02, 25, 26 and the negativeFixtures table) against
// schemas/report.v2.json, and checks that doctor --json carries report_schema 2.
func TestReportSchemaE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	schemaPath := filepath.Join(root, "schemas", "report.v2.json")

	t.Run("01_vacuous_tests", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "01_vacuous_tests"), workDir)
		_, _, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		validateAgainstSchema(t, schemaPath, []byte(raw))
	})

	t.Run("02_contract_drift", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "02_contract_drift"), workDir)
		code, _, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--image", image, "--json")
		if code != 0 {
			t.Fatalf("contract setup failed:\n%s", raw)
		}
		validateAgainstSchema(t, schemaPath, []byte(raw))
		if err := os.WriteFile(filepath.Join(workDir, "test_drift.c"), []byte("#include \"drift.h\"\nint main(void) { return 0; }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		_, _, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
		validateAgainstSchema(t, schemaPath, []byte(raw))
	})

	for _, tc := range negativeFixtures {
		t.Run(tc.dir, func(t *testing.T) {
			t.Parallel() // CP 8.27b: each fixture has its own directory
			workDir := negativeFixtureDir(t, bin, image, root, tc.dir, tc.gate)
			_, _, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			validateAgainstSchema(t, schemaPath, []byte(raw))
		})
	}

	// 25: the brownfield ratchet fixture (contract, failing verify, ratchet init).
	t.Run("25_ratchet_regression", func(t *testing.T) {
		workDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "25_ratchet_regression"), workDir)
		for _, args := range [][]string{
			{"check", workDir, "--phase", "contract"},
			{"check", workDir, "--phase", "verify"},
			{"ratchet", "init", workDir},
		} {
			_, _, raw := runTartarusJSON(t, bin, append(args, "--image", image, "--json")...)
			validateAgainstSchema(t, schemaPath, []byte(raw))
		}
	})

	// 26: triage emits its own payload (not a diag.Report); it must carry
	// report_schema 2 as well.
	t.Run("26_triage_mixed_repo", func(t *testing.T) {
		triageDir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "negative", "26_triage_mixed_repo"), triageDir)
		out, err := exec.Command(bin, "triage", triageDir, "--image", image, "--json").Output()
		if err != nil && len(out) == 0 {
			t.Fatalf("triage: %v", err)
		}
		var tr map[string]any
		if err := json.Unmarshal(out, &tr); err != nil {
			t.Fatalf("triage output is not JSON: %v\n%s", err, out)
		}
		if tr["report_schema"] != float64(diag.ReportSchemaVersion) {
			t.Fatalf("triage report_schema = %v, want %d", tr["report_schema"], diag.ReportSchemaVersion)
		}
	})

	t.Run("doctor", func(t *testing.T) {
		_, _, raw := runTartarusJSON(t, bin, "doctor", "--image", image, "--json")
		validateAgainstSchema(t, schemaPath, []byte(raw))
	})
}

// lockFixture copies a negative fixture into a temp dir and writes its
// contract lock the way TestNegativeFixturesE2E does (fixtures ship unlocked).
func lockFixture(t *testing.T, root, name string) string {
	t.Helper()
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", name), workDir)
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	return workDir
}

// TestBudgetE2E (CP 1.2) runs the card's --max-diagnostics checks on fixture
// 27: with a budget of 1 the shown list matches summary.shown and the totals
// stay complete; with 0 nothing is truncated; the exit code stays non-zero.
func TestBudgetE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	schemaPath := filepath.Join(root, "schemas", "report.v2.json")
	workDir := lockFixture(t, root, "27_line_length")

	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--max-diagnostics", "1", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected failure with a budget of 1")
	}
	validateAgainstSchema(t, schemaPath, []byte(raw))
	if rep.Summary == nil || rep.Summary.Total < rep.Summary.Shown || len(rep.Diagnostics) != rep.Summary.Shown || rep.Summary.Shown > 1 {
		t.Fatalf("budget 1: bad summary %+v with %d diagnostics", rep.Summary, len(rep.Diagnostics))
	}

	code, rep, raw = runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--max-diagnostics", "0", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected failure with an unlimited budget")
	}
	validateAgainstSchema(t, schemaPath, []byte(raw))
	if rep.Summary == nil || rep.Summary.Truncated {
		t.Fatalf("budget 0: truncated or missing summary: %+v", rep.Summary)
	}
	assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-LINE-LEN", "llen.c", 4, `\(109 columns\)`})
}

// TestSarifE2E (CP 1.4) runs fixture 03 (locked copy) with --format sarif and
// checks the SARIF 2.1.0 shape: results reference declared rules, fingerprints
// are present, URIs are relative. With TARTARUS_SARIF_OUT set it also writes
// the document there for `make sarif-validate` (pinned check-jsonschema).
func TestSarifE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "03_recursion")
	code, _, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--format", "sarif")
	if code == 0 {
		t.Fatalf("expected verify of 03 to fail")
	}
	if out := os.Getenv("TARTARUS_SARIF_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID              string            `json:"ruleId"`
				PartialFingerprints map[string]string `json:"partialFingerprints"`
				Locations           []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(raw), &log); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	if log.Version != "2.1.0" || len(log.Runs) != 1 || len(log.Runs[0].Results) == 0 {
		t.Fatalf("bad SARIF shape:\n%s", raw)
	}
	declared := map[string]bool{}
	for _, r := range log.Runs[0].Tool.Driver.Rules {
		declared[r.ID] = true
	}
	sawRecursion := false
	for _, r := range log.Runs[0].Results {
		if !declared[r.RuleID] {
			t.Fatalf("result rule %s not declared in driver.rules", r.RuleID)
		}
		if len(r.PartialFingerprints["tartarus/v1"]) != 16 {
			t.Fatalf("result %s: missing tartarus/v1 fingerprint", r.RuleID)
		}
		for _, l := range r.Locations {
			if u := l.PhysicalLocation.ArtifactLocation.URI; strings.HasPrefix(u, "/") {
				t.Fatalf("absolute URI %q", u)
			}
		}
		sawRecursion = sawRecursion || r.RuleID == "T-L1-NO-RECURSION"
	}
	if !sawRecursion {
		t.Fatalf("T-L1-NO-RECURSION missing from SARIF results")
	}
}

// hashTree hashes every regular file under dir (path + content), in order.
func hashTree(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		fmt.Fprintf(h, "%s\x00%x\x00", rel, sha256.Sum256(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestFixApplyUnlockedE2E (CP 1.5): examples/ringbuf (clean) with the stamp
// removed from its unlocked source; the dry run changes nothing, --apply
// writes the stamp back, the fast re-verify passes and no retry is consumed.
func TestFixApplyUnlockedE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, fixture(root, "examples", "ringbuf"), workDir)
	stamp := "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n"
	src := filepath.Join(workDir, "ringbuf.c")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), stamp) {
		t.Fatalf("examples/ringbuf/ringbuf.c no longer starts with the current stamp")
	}
	if err := os.WriteFile(src, b[len(stamp):], 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}
	stBefore, _ := contract.LoadState(workDir)

	before := hashTree(t, workDir)
	out, err := exec.Command(bin, "fix", workDir, "--image", image, "--json").Output()
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "+/* @tartarus-file") {
		t.Fatalf("dry run diff lacks the stamp:\n%s", out)
	}
	if hashTree(t, workDir) != before {
		t.Fatalf("dry run wrote files")
	}

	out, err = exec.Command(bin, "fix", workDir, "--apply", "--image", image, "--json").Output()
	if err != nil {
		t.Fatalf("fix --apply failed: %v\n%s", err, out)
	}
	b, err = os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), stamp) {
		t.Fatalf("stamp not written as line 1:\n%s", b)
	}
	stAfter, _ := contract.LoadState(workDir)
	if stBefore != nil && stAfter != nil && stAfter.Attempts != stBefore.Attempts {
		t.Fatalf("fix consumed a retry: attempts %d -> %d", stBefore.Attempts, stAfter.Attempts)
	}
}

// stampFixtures (CP 3.8) are the three schema=2 stamps that disagree with
// their manifest, with what the finding says of each; TestStampTierMismatchE2E
// runs them (not the table).
var stampFixtures = map[string]string{
	"72_stamp_nonportable_in_portable": "compliance=non_portable, but tartarus.json declares portable",
	"73_stamp_portable_in_nonportable": "compliance=portable, but tartarus.json declares c17_strict",
	"79_stamp_empty_reason":            "stamp has an empty reason",
}

// TestStampTierMismatchE2E (CP 3.8): a stamp whose compliance disagrees with
// the manifest, or a non-portable stamp with no reason, fails
// T-STAMP-TIER-MISMATCH on L1-tartarus-lint, and the report matches the schema.
func TestStampTierMismatchE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	for name, says := range stampFixtures {
		t.Run(name, func(t *testing.T) {
			workDir := lockFixture(t, root, name)
			code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			if code == 0 || rep.Status == diag.StatusPass {
				t.Fatalf("expected verify to fail:\n%s", raw)
			}
			assertFinding(t, rep, planted{"L1-tartarus-lint", "T-STAMP-TIER-MISMATCH", "np.c", 1, says})
			for _, d := range rep.Diagnostics {
				if d.RuleID == "T-STAMP-TIER-MISMATCH" && !strings.HasSuffix(d.File, "np.c") {
					t.Fatalf("mismatch must point at np.c (the only mis-stamped file): %+v", d)
				}
			}
			validateAgainstSchema(t, filepath.Join(root, "schemas", "report.v2.json"), []byte(raw))
		})
	}
}

// v2StampSlice copies testdata/negprobe_ok (a portable schema_version 2
// slice with schema=2 stamps) without its lock and replaces line 1 of np.c.
func v2StampSlice(t *testing.T, root, firstLine string) string {
	t.Helper()
	workDir := t.TempDir()
	copyDir(t, fixture(root, "testdata", "negprobe_ok"), workDir)
	src := filepath.Join(workDir, "np.c")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	body := string(b)
	if i := strings.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	}
	if firstLine != "" {
		body = firstLine + "\n" + body
	}
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return workDir
}

func lockDir(t *testing.T, dir string) {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
}

// TestStampSchema1OnV2E2E (CP 3.8): a schema=1 stamp in a schema_version 2
// slice is T-L1-PROVENANCE-STAMP with the hint to run tartarus upgrade.
func TestStampSchema1OnV2E2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := v2StampSlice(t, root, "/* @tartarus-file version="+version.Number+" schema=1 env=freestanding mem=no_alloc */")
	lockDir(t, workDir)
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected verify to fail:\n%s", raw)
	}
	assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-PROVENANCE-STAMP", "np.c", 1, `^File carries a schema=1 provenance stamp`})
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-L1-PROVENANCE-STAMP" && !strings.Contains(d.Hint, "tartarus upgrade") {
			t.Fatalf("hint must say to run tartarus upgrade: %+v", d)
		}
		if d.RuleID == "T-STAMP-TIER-MISMATCH" {
			t.Fatalf("a schema=1 stamp is not a tier mismatch: %+v", d)
		}
	}
}

// TestStampMemMismatchE2E (CP 7.1): a schema=2 stamp whose mem= differs
// from the manifest's memory is T-L1-PROVENANCE-STAMP on L1-tartarus-lint,
// pointing at the mis-stamped file, and is not a tier mismatch.
func TestStampMemMismatchE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := v2StampSlice(t, root, "/* @tartarus-file version="+version.Number+" schema=2 env=freestanding mem=static compliance=portable */")
	lockDir(t, workDir)
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected verify to fail:\n%s", raw)
	}
	assertFinding(t, rep, planted{"L1-tartarus-lint", "T-L1-PROVENANCE-STAMP", "np.c", 1, `declares mem=static, but tartarus.json declares memory no_alloc`})
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-L1-PROVENANCE-STAMP" {
			if !strings.HasSuffix(d.File, "np.c") || !strings.Contains(d.Message, "mem=static") || !strings.Contains(d.Message, "memory no_alloc") {
				t.Fatalf("mem mismatch must point at np.c and name both values: %+v", d)
			}
		}
		if d.RuleID == "T-STAMP-TIER-MISMATCH" {
			t.Fatalf("a mem= mismatch is not a tier mismatch: %+v", d)
		}
	}
	validateAgainstSchema(t, filepath.Join(root, "schemas", "report.v2.json"), []byte(raw))
}

// TestFixWritesV2StampE2E (CP 3.8): fix --apply writes the schema=2 stamp
// from the manifest for a missing one: compliance=portable in a portable
// slice, compliance=non_portable profile=<tier> reason=<compliance_reason>
// otherwise. The fixed slice then passes the stamp checks.
func TestFixWritesV2StampE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	cases := []struct {
		name, dir, want string
	}{
		{"portable", "negprobe_ok",
			"/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */"},
		{"c17_strict", "negative/73_stamp_portable_in_nonportable",
			"/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason=Fixture slice declared at the C17 tier (CP 3.8) */"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			copyDir(t, filepath.Join(root, "testdata", filepath.FromSlash(tc.dir)), workDir)
			src := filepath.Join(workDir, "np.c")
			b, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			body := string(b)
			body = body[strings.IndexByte(body, '\n')+1:]
			if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			lockDir(t, workDir)
			// fix exits non-zero while other findings remain (the c17_strict
			// fixture is plain C89, so CP 3.9 also reports its stamps as
			// unjustified); what matters here is that the stamp was applied.
			out, _ := exec.Command(bin, "fix", workDir, "--apply", "--image", image, "--json").Output()
			var fr struct {
				Applied bool `json:"applied"`
			}
			if err := json.Unmarshal(out, &fr); err != nil || !fr.Applied {
				t.Fatalf("fix --apply did not apply: %v\n%s", err, out)
			}
			b, err = os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			if first := strings.SplitN(string(b), "\n", 2)[0]; first != tc.want {
				t.Fatalf("line 1 after fix:\n got %q\nwant %q", first, tc.want)
			}
			_, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
			lintRan := false
			for _, g := range rep.Gates {
				if g.Name == "L1-tartarus-lint" {
					lintRan = true
					if g.Status != diag.StatusPass {
						t.Fatalf("L1-tartarus-lint must pass after the fix:\n%s", raw)
					}
				}
			}
			if !lintRan {
				t.Fatalf("L1-tartarus-lint did not run after the fix:\n%s", raw)
			}
			for _, d := range rep.Diagnostics {
				if (d.RuleID == "T-L1-PROVENANCE-STAMP" || d.RuleID == "T-STAMP-TIER-MISMATCH") && strings.HasSuffix(d.File, "np.c") {
					t.Fatalf("fixed np.c still fails the stamp checks: %+v", d)
				}
			}
		})
	}
}

// TestStampLazyE2E (CP 3.9): a c99_strict slice whose files carry
// non-portable stamps but contain only C89 fails T-STAMP-UNJUSTIFIED on
// L1-stamp-justified, naming the scanner class found.
func TestStampLazyE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "85_lazy_stamp")
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected verify to fail:\n%s", raw)
	}
	assertFinding(t, rep, planted{"L1-stamp-justified", "T-STAMP-UNJUSTIFIED", "np.c", 1, `nothing here needs c99_strict`}, planted{"L1-stamp-justified", "T-STAMP-UNJUSTIFIED", "np.h", 1, `nothing here needs c99_strict`}, planted{"L1-stamp-justified", "T-STAMP-UNJUSTIFIED", "test_np.c", 1, `nothing here needs c99_strict`})
	// CP 3.11: a real check report carries compliance_report, loud here.
	if cr := rep.ComplianceReport; cr == nil || cr.Tier != "c99_strict" || cr.Portable || cr.PortableRatio != 0 || len(cr.SkippedGates) == 0 {
		t.Fatalf("compliance_report missing or wrong: %+v", rep.ComplianceReport)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-STAMP-UNJUSTIFIED" && !strings.Contains(d.Message, "class CORE: nothing here needs c99_strict") {
			t.Fatalf("message must name the class found: %q", d.Message)
		}
		if d.RuleID == "T-STAMP-TIER-MISMATCH" {
			t.Fatalf("the stamps agree with the manifest; only the evidence is missing: %+v", d)
		}
	}
	validateAgainstSchema(t, filepath.Join(root, "schemas", "report.v2.json"), []byte(raw))
}

// TestStampPortableSkipsGate (CP 3.9): a slice with only portable stamps
// never scans a file; L1-stamp-justified is skipped with the reason.
func TestStampPortableSkipsGate(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, fixture(root, "testdata", "negprobe_ok"), workDir)
	lockDir(t, workDir)
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("portable slice must pass verify:\n%s", raw)
	}
	found := false
	for _, g := range rep.Gates {
		if g.Name == "L1-stamp-justified" {
			found = true
			if g.Status != diag.StatusSkipped || !strings.Contains(g.Summary, "no non-portable stamps") {
				t.Fatalf("want L1-stamp-justified skipped with a reason, got %+v", g)
			}
		}
	}
	if !found {
		t.Fatalf("L1-stamp-justified missing from the report:\n%s", raw)
	}
	if cr := rep.ComplianceReport; cr == nil || !cr.Portable || cr.PortableRatio != 1 {
		t.Fatalf("portable slice: compliance_report missing or wrong: %+v", rep.ComplianceReport)
	}
}

// TestContagionFixtures (CP 3.10): each fixture's app slice depends on a
// slice it may not depend on; check fails T-L0-TIER-CONTAGION at L0-deps,
// naming both slices, before any sandbox gate runs. The C-on-C++ case is
// checked in memory: no manifest can declare a C++ tier before CP 4.6a.
func TestContagionFixtures(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	cases := map[string][2]string{
		"86_tier_contagion_portable_on_c99": {"cg86_app", "cg86_dep"},
		"87_tier_contagion_lp64_on_gnu":     {"cg87_app", "cg87_dep"},
		"88_tier_contagion_quarantine":      {"cg88_app", "cg88_quarantine"},
		"89_tier_contagion_c23_on_gnu":      {"cg89_app", "cg89_dep"},
	}
	for name, slices := range cases {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			copyDir(t, filepath.Join(root, "testdata", "negative", name), work)
			code, rep, raw := runTartarusJSON(t, bin, "check", filepath.Join(work, "app"), "--phase", "verify", "--image", image, "--json")
			if code == 0 || rep.Status == diag.StatusPass {
				t.Fatalf("expected failure:\n%s", raw)
			}
			assertFinding(t, rep, planted{"L0-deps", "T-L0-TIER-CONTAGION", "tartarus.json", 0, `^slice "` + slices[0] + `" .* depends on slice "` + slices[1] + `"`})
			if len(rep.Gates) != 1 || rep.Gates[0].Name != "L0-deps" {
				t.Fatalf("no gate may run after the firewall fails, got %+v", rep.Gates)
			}
			for _, d := range rep.Diagnostics {
				if !strings.Contains(d.Message, slices[0]) || !strings.Contains(d.Message, slices[1]) {
					t.Fatalf("diagnostic must name both slices: %q", d.Message)
				}
			}
		})
	}
	c := &contract.Manifest{Name: "c", Compliance: "gnu17_linux", Triage: "tartarus_core"}
	cxx := &contract.Manifest{Name: "cxx", Compliance: "cxx17_strict", Triage: "tartarus_core"}
	if len(contract.CheckDepEdge(c, cxx)) != 1 {
		t.Fatal("a C slice depending on a C++ slice must break the firewall")
	}
}

// TestContagionUpwardAllowed (CP 3.10): a gnu11_linux slice and a c23_strict
// slice may depend on a portable slice; check gets past L0-deps into the
// sandbox gates with no T-L0-TIER-CONTAGION. A cxx17_strict slice on a
// gnu11_linux slice (one rung apart) is allowed, checked in memory.
func TestContagionUpwardAllowed(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	work := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "contagion_ok"), work)
	lockDir(t, filepath.Join(work, "dep"))
	for _, app := range []string{"gnu_app", "c23_app"} {
		t.Run(app, func(t *testing.T) {
			dir := filepath.Join(work, app)
			lockDir(t, dir)
			_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
			sandbox := false
			for _, g := range rep.Gates {
				if g.Name == "L0-deps" && g.Status == diag.StatusFail {
					t.Fatalf("L0-deps failed:\n%s", raw)
				}
				if strings.HasPrefix(g.Name, "L1-") {
					sandbox = true
				}
			}
			for _, d := range rep.Diagnostics {
				if d.RuleID == "T-L0-TIER-CONTAGION" || d.Gate == "L0-deps" {
					t.Fatalf("unexpected dependency diagnostic %+v", d)
				}
			}
			if !sandbox {
				t.Fatalf("check never reached the sandbox gates:\n%s", raw)
			}
		})
	}
	gnu := &contract.Manifest{Name: "gnu", Compliance: "gnu11_linux", Triage: "tartarus_core"}
	cxx := &contract.Manifest{Name: "cxx", Compliance: "cxx17_strict", Triage: "tartarus_core"}
	if bad := contract.CheckDepEdge(cxx, gnu); len(bad) != 0 {
		t.Fatalf("cxx17_strict on gnu11_linux must pass: %v", bad)
	}
}

// TestGuestAssertLocatedE2E (CP 2.2, D4): a t_assert that fails on a known
// line is reported with that file and line by the DOS and LEON3 gates, which
// read the guest marker through the shared ParseAssertMarker.
func TestGuestAssertLocatedE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "67_guest_assert_located")
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected failure:\n%s", raw)
	}
	// CP 3.5: the marker now goes out through t_rt_write and the program ends
	// on t_rt_trap on every lane; native, musl, ASan and SPARC-user (rule "")
	// are matched by gate.
	for _, want := range []struct{ gate, rule string }{
		{"L2-dos", "T-L2-DOS-ASSERT"},
		{"L3-sparc-leon3", "T-L3-SPARC-ASSERT"},
		{"L4-gcc-O2", ""},
		{"L4-musl", ""},
		{"L4-asan-ubsan", ""},
	} {
		found := false
		for _, d := range rep.Diagnostics {
			if d.Gate != want.gate || (want.rule != "" && d.RuleID != want.rule) {
				continue
			}
			found = true
			if d.File != "gassert.c" || d.Line != 5 || !strings.HasPrefix(d.Message, "assertion failed: v < 8U") {
				t.Errorf("%s: got file=%q line=%d message=%q, want gassert.c:5 \"assertion failed: v < 8U\"", want.rule, d.File, d.Line, d.Message)
			}
			// CP 3.6: killed by the 3.5 assert trap, classed by its marker.
			if d.FaultClass != diag.FaultAssert {
				t.Errorf("%s: fault_class %q, want %q", want.gate, d.FaultClass, diag.FaultAssert)
			}
		}
		if !found {
			t.Errorf("no %s/%s diagnostic:\n%s", want.gate, want.rule, raw)
		}
	}

	// L3-sparc-user and L3-sparc64-user (CP 7.13e) run only for hosted
	// slices: the same fixture, made hosted, must locate the assert on both.
	hosted := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "67_guest_assert_located"), hosted)
	mp := filepath.Join(hosted, "tartarus.json")
	mb, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp, []byte(strings.Replace(string(mb), `"env": "freestanding"`, `"env": "hosted"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	hm, err := contract.LoadManifest(hosted)
	if err != nil {
		t.Fatalf("load hosted manifest: %v", err)
	}
	lf, err := contract.ComputeLock(hosted, hm)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := contract.WriteLock(hosted, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	for _, userGate := range []string{"L3-sparc-user", "L3-sparc64-user"} {
		_, hrep, hraw := runTartarusJSON(t, bin, "check", hosted, "--phase", "verify", "--only", userGate, "--image", image, "--json")
		located := false
		for _, d := range hrep.Diagnostics {
			if d.Gate == userGate && d.File == "gassert.c" && d.Line == 5 && strings.HasPrefix(d.Message, "assertion failed: v < 8U") && d.FaultClass == diag.FaultAssert {
				located = true
			}
		}
		if !located {
			t.Errorf("%s did not locate gassert.c:5 with fault_class assert:\n%s", userGate, hraw)
		}
	}

	// L2-dos builds 32-bit only on a 16-bit overflow: the same fixture plus a
	// 66000-byte table (after line 5) takes the DOS/32A fallback, which links
	// the DOS port kit (arch/dos/t_rt_port.c) compiled for the flat model
	// (CP 8.21c; formerly the flat-model half of the assembly port kit).
	big := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "67_guest_assert_located"), big)
	appendFile := func(name, text string) {
		f, err := os.OpenFile(filepath.Join(big, name), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	appendFile("gassert.c", "struct gassert_big_s {\n    t_u8 a[32000];\n    t_u8 b[32000];\n    t_u8 c[2000];\n};\n"+
		"static const struct gassert_big_s g_gassert_big = { {0}, {0}, {0} };\n"+
		"t_u8 gassert_big(t_u32 i)\n{\n    return g_gassert_big.b[i % 32000UL];\n}\n")
	hb, err := os.ReadFile(filepath.Join(big, "gassert.h"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(big, "gassert.h"), []byte(strings.Replace(string(hb),
		"t_u32 gassert_check(t_u32 v);", "t_u32 gassert_check(t_u32 v);\nt_u8 gassert_big(t_u32 i);", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	bm, err := contract.LoadManifest(big)
	if err != nil {
		t.Fatalf("load big manifest: %v", err)
	}
	blf, err := contract.ComputeLock(big, bm)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := contract.WriteLock(big, blf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	_, brep, braw := runTartarusJSON(t, bin, "check", big, "--phase", "verify", "--only", "L2-dos", "--image", image, "--json")
	located := false
	for _, d := range brep.Diagnostics {
		if d.Gate == "L2-dos" && d.RuleID == "T-L2-DOS-ASSERT" && d.File == "gassert.c" && d.Line == 5 &&
			strings.HasPrefix(d.Message, "assertion failed: v < 8U") {
			located = true
		}
	}
	if !located || !strings.Contains(braw, "32-bit extended fallback assertion failed") {
		t.Errorf("L2-dos 32-bit fallback did not locate gassert.c:5:\n%s", braw)
	}
}

// dosOnlyDiag runs one fixture through L2-dos only and returns the L2-dos
// diagnostics (CP 2.4).
func dosOnlyDiag(t *testing.T, fixture string) ([]diag.Diagnostic, string) {
	t.Helper()
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, fixture)
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L2-dos", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected failure:\n%s", raw)
	}
	var out []diag.Diagnostic
	for _, d := range rep.Diagnostics {
		if d.Gate == "L2-dos" {
			out = append(out, d)
		}
	}
	return out, raw
}

// TestDosFaultLocatedE2E (CP 2.4): a 16-bit divide by a runtime zero is
// located through the wlink map and the OMF line records at divz.c:6.
func TestDosFaultLocatedE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	ds, raw := dosOnlyDiag(t, "68_dos_div_located")
	for _, d := range ds {
		if d.RuleID != "T-L2-DOS-FAULT" {
			continue
		}
		if !strings.Contains(d.Message, "divz_ratio") || d.File != "divz.c" || d.Line != 6 {
			t.Fatalf("got file=%q line=%d message=%q, want divz.c:6 naming divz_ratio", d.File, d.Line, d.Message)
		}
		return
	}
	t.Fatalf("no L2-dos/T-L2-DOS-FAULT diagnostic:\n%s", raw)
}

// TestDos32Unlocated (CP 2.4): the 32-bit DOS/32A fallback has no fault
// handler, so its divide by zero is reported as unlocated, never as located.
func TestDos32Unlocated(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	ds, raw := dosOnlyDiag(t, "69_dos32_div_unlocated")
	if len(ds) == 0 {
		t.Fatalf("no L2-dos diagnostic:\n%s", raw)
	}
	for _, d := range ds {
		if d.RuleID == "T-L2-DOS-FAULT" || d.File != "" || d.Line != 0 {
			t.Fatalf("32-bit fault claimed as located: %+v", d)
		}
		if !strings.HasPrefix(d.Message, "unlocated (no fault handler in 32-bit mode)") {
			t.Fatalf("want the unlocated prefix, got rule=%s message=%q", d.RuleID, d.Message)
		}
	}
}

// The size gate still measures a linked 32-bit fallback whose executable
// fails the separate DOS runtime gate.
func TestSizeDOSFallback(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := lockFixture(t, root, "69_dos32_div_unlocated")
	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L4-size", "--image", image, "--json")
	if code != 0 {
		t.Fatalf("size-only check failed: %s", raw)
	}
	for _, gate := range rep.Gates {
		if gate.Name == "L4-size" && gate.Status == diag.StatusPass {
			for _, size := range gate.Sizes {
				if size.Lane == "dos32" && size.Text > 0 && size.ROData > 65536 {
					return
				}
			}
		}
	}
	t.Fatalf("size report lacks the DOS32 fallback artifact's large table: %s", raw)
}

// TestCppcheckMisraRekeyE2E (CP 2.8): a Cppcheck MISRA finding still reaches
// the report, numbered by MISRA C:2025, and the report never names the
// addon's legacy edition year (spelled indirectly: only the adapter may).
func TestCppcheckMisraRekeyE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "70_cppcheck_misra_rekey")
	_, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L1-cppcheck-misra", "--image", image, "--json")
	// The repro line names the random temporary directory, digits included.
	if legacyYear := fmt.Sprint(2011 + 1); strings.Contains(strings.ReplaceAll(raw, workDir, ""), legacyYear) {
		t.Fatalf("report mentions %s:\n%s", legacyYear, raw)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-MISRA-7.1" && d.File == "octal.c" {
			return
		}
	}
	t.Fatalf("no T-MISRA-7.1 at octal.c from the octal-constant fixture:\n%s", raw)
}

// TestImplProfileE2E (CP 2.10): re-probing every lane in the image gives
// exactly the committed docs/impl/profile.json, the lanes differ where their
// ABIs differ, and every probed lane keeps 31-character external names
// distinct and case-sensitive.
func TestImplProfileE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	cmd := exec.Command(bin, "doctor", "--image", image, "--impl-profile", "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("doctor --impl-profile: %v\n%s", err, stderr.String())
	}
	var live, committed gates.ImplProfile
	if err := json.Unmarshal(stdout.Bytes(), &live); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "impl", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &committed); err != nil {
		t.Fatal(err)
	}
	lj, _ := json.Marshal(live)
	cj, _ := json.Marshal(committed)
	if string(lj) != string(cj) {
		t.Fatalf("live profile differs from docs/impl/profile.json; run `make impl-profile`\nlive: %s", lj)
	}
	byLane := map[string]*gates.ImplValues{}
	for _, l := range live.Lanes {
		if l.Values == nil {
			continue
		}
		byLane[l.Lane] = l.Values
		if l.Values.ExtNameSignificance.Significant < 31 || !l.Values.ExtNameSignificance.CaseSensitive {
			t.Errorf("%s: external names are not 31-significant and case-sensitive", l.Lane)
		}
	}
	for lane, want := range map[string]int{"l4-gcc": 64, "l2-dos16": 32, "l3-sparc-user": 32, "l3-sparc64-user": 64} {
		if v := byLane[lane]; v == nil || v.LongWidth != want {
			t.Errorf("%s: long width %v, want %d", lane, v, want)
		}
	}
	// CP 7.13e: the first lane that is both LP64 and big-endian.
	if v := byLane["l3-sparc64-user"]; v == nil || v.ByteOrder != "big-endian" || v.PointerWidth != 64 {
		t.Errorf("l3-sparc64-user must probe big-endian with 64-bit pointers: %+v", v)
	}
	if v := byLane["l3-sparc-leon3"]; v == nil || v.ByteOrder != "big-endian" {
		t.Error("l3-sparc-leon3 must probe big-endian")
	}
	if v := byLane["l2-dos16"]; v == nil || v.IntWidth != 16 {
		t.Error("l2-dos16 must probe a 16-bit int (no silent 32-bit fallback)")
	}
	// CP 2.10a: the image ships Watcom's 16-bit math libraries.
	for lane, v := range byLane {
		if !v.FloatAvailable || !v.FloatBinary32 || !v.DoubleBinary64 {
			t.Errorf("%s: float/double must be available with IEEE layouts", lane)
		}
	}
}

// TestDOS16FloatFixture (CP 2.10a): a slice using double arithmetic passes
// L2-dos in 16-bit real mode; the lane never reports the 32-bit fallback.
// CP 6.12a: it then also runs (and passes) in 32-bit DOS.
func TestDOS16FloatFixture(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "dos16_float"), workDir)
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L2-dos", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("expected dos16_float to pass L2-dos, got code=%d:\n%s", code, raw)
	}
	for _, g := range rep.Gates {
		if g.Name == "L2-dos" {
			if g.Status != diag.StatusPass || g.Summary != "16-bit real mode + 32-bit DOS/32A" {
				t.Fatalf("want L2-dos pass in 16-bit real mode, got status=%s summary=%q:\n%s", g.Status, g.Summary, raw)
			}
			return
		}
	}
	t.Fatalf("no L2-dos gate in report:\n%s", raw)
}

// TestF64BitsDiffExecE2E (CP 6.10): the float trace of testdata/f64_bits_ok
// (known patterns, NaN, a sum a double-rounding lane gets wrong, a multiply-add
// a fusing lane gets wrong) is identical on every L4-diff-exec lane: native
// gcc and clang, DOS, LEON3 and SPARC user. TestEmitF64Bits pins the exact
// host bytes of the same shared printer, so identity means every lane prints
// the known patterns.
func TestF64BitsDiffExecE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	// The fixture depends on ../../core/t_f64 (CP 6.10a), which depends on
	// ../t_u64: mirror the repository layout so both paths resolve.
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "testdata", "f64_bits_ok")
	copyDir(t, filepath.Join(root, "testdata", "f64_bits_ok"), workDir)
	copyDir(t, fixture(root, "core", "t_f64"), filepath.Join(tmp, "core", "t_f64"))
	copyDir(t, fixture(root, "core", "t_u64"), filepath.Join(tmp, "core", "t_u64"))
	for _, dep := range []string{"t_f64", "t_u64"} {
		// copyDir skips lock files; a dependency needs its committed lock.
		lock, err := os.ReadFile(fixture(root, "core", dep, contract.LockFilename))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmp, "core", dep, contract.LockFilename), lock, 0644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}
	code, rep, raw := runTartarusJSON(t, bin, "diff", workDir, "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("want f64_bits_ok L4-diff-exec to pass, got code=%d:\n%s", code, raw)
	}
	for _, g := range rep.Gates {
		if g.Name == "L4-diff-exec" {
			if g.Status != diag.StatusPass {
				t.Fatalf("L4-diff-exec %s:\n%s", g.Status, raw)
			}
			t.Logf("L4-diff-exec: %s", g.Summary)
			for _, lane := range []string{"dos16", "dos32", "leon3"} { // CP 6.12a: both DOS modes
				if !strings.Contains(strings.ToLower(g.Summary), lane) {
					t.Errorf("L4-diff-exec summary %q does not name a %s trace", g.Summary, lane)
				}
			}
			return
		}
	}
	t.Fatalf("no L4-diff-exec gate in report:\n%s", raw)
}

// TestDOS16LinkFailFixture (CP 2.10a): an undefined external fails the 16-bit
// lane with T-L2-DOS16-LINK and the linker's own message; no fallback.
func TestDOS16LinkFailFixture(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "74_dos16_undef_extern")
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L2-dos", "--image", image, "--json")
	if code == 0 || rep.Status == diag.StatusPass {
		t.Fatalf("expected 74_dos16_undef_extern to fail L2-dos, got code=%d:\n%s", code, raw)
	}
	found := false
	for _, d := range rep.Diagnostics {
		if d.Gate == "L2-dos" && d.RuleID == "T-L2-DOS16-LINK" && strings.Contains(d.Message, "t_missing_symbol") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no L2-dos T-L2-DOS16-LINK diagnostic naming t_missing_symbol:\n%s", raw)
	}
	for _, g := range rep.Gates {
		if g.Name == "L2-dos" {
			if !strings.Contains(g.Summary, "16-bit") || strings.Contains(g.Summary, "32-bit") {
				t.Fatalf("expected a 16-bit link failure, got summary=%q:\n%s", g.Summary, raw)
			}
			return
		}
	}
	t.Fatalf("no L2-dos gate in report:\n%s", raw)
}

// TestSuppressionFixtures (CP 2.11, Q39): a suppression marker in a Tier 0
// slice fails L1-no-suppress with T-L1-SUPPRESSION at the marker's line,
// in the full Layer 1 run (--fast) and alone (--only).
func TestSuppressionFixtures(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	for _, tc := range []struct {
		dir  string
		line int
	}{
		{"75_suppress_cppcheck_comment", 8},
		{"76_suppress_gcc_pragma", 4},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			workDir := lockFixture(t, root, tc.dir)
			for _, mode := range [][]string{{"--fast"}, {"--only", "L1-no-suppress"}} {
				args := append([]string{"check", workDir, "--phase", "verify"}, mode...)
				args = append(args, "--image", image, "--json")
				code, rep, raw := runTartarusJSON(t, bin, args...)
				if code == 0 || rep.Status == diag.StatusPass {
					t.Fatalf("%v: expected failure:\n%s", mode, raw)
				}
				found := false
				for _, d := range rep.Diagnostics {
					if d.Gate == "L1-no-suppress" && d.RuleID == "T-L1-SUPPRESSION" && d.File == "clamp.c" && d.Line == tc.line {
						found = true
					}
				}
				if !found {
					t.Fatalf("%v: no T-L1-SUPPRESSION at clamp.c:%d:\n%s", mode, tc.line, raw)
				}
			}
		})
	}
}

// TestC23KeywordFixture (CP 2.15a): valid C89 that names a local bool fails
// L1-c23-forward with T-C23-FORWARD at that line, in the full Layer 1 run
// (--fast) and alone (--only), and still passes L1-gcc alone.
func TestC23KeywordFixture(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := lockFixture(t, root, "78_c23_keyword_ident")
	for _, mode := range [][]string{{"--fast"}, {"--only", "L1-c23-forward"}} {
		args := append([]string{"check", workDir, "--phase", "verify"}, mode...)
		args = append(args, "--image", image, "--json")
		code, rep, raw := runTartarusJSON(t, bin, args...)
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("%v: expected failure:\n%s", mode, raw)
		}
		found := false
		for _, d := range rep.Diagnostics {
			if d.Gate == "L1-c23-forward" && d.RuleID == "T-C23-FORWARD" && d.File == "c23kw.c" && d.Line == 6 {
				found = true
			}
		}
		if !found {
			t.Fatalf("%v: no T-C23-FORWARD at c23kw.c:6:\n%s", mode, raw)
		}
	}
	code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L1-gcc", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("L1-gcc alone must pass:\n%s", raw)
	}
}

// TestCompilerEvidence (CP 2.16): every guideline recorded as enforced by
// the compiler has a slice under testdata/compiler_evidence that fails the
// expected compile gate with the expected rule in ev.c.
func TestCompilerEvidence(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	base := filepath.Join(root, "testdata", "compiler_evidence")
	raw, err := os.ReadFile(filepath.Join(base, "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exp struct {
		Items []struct{ Guideline, Dir, Gate, Rule string }
	}
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}
	if len(exp.Items) == 0 {
		t.Fatal("expect.json lists no items")
	}
	for _, it := range exp.Items {
		t.Run(it.Dir, func(t *testing.T) {
			workDir := t.TempDir()
			copyDir(t, filepath.Join(base, it.Dir), workDir)
			m, err := contract.LoadManifest(workDir)
			if err != nil {
				t.Fatal(err)
			}
			lf, err := contract.ComputeLock(workDir, m)
			if err != nil {
				t.Fatal(err)
			}
			if err := contract.WriteLock(workDir, lf); err != nil {
				t.Fatal(err)
			}
			code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", it.Gate, "--image", image, "--json")
			if code == 0 || rep.Status == diag.StatusPass {
				t.Fatalf("%s: %s passed; expected a compile failure:\n%s", it.Guideline, it.Gate, out)
			}
			var got []string
			for _, d := range rep.Diagnostics {
				if d.Gate == it.Gate && d.File == "ev.c" {
					if d.RuleID == it.Rule {
						return
					}
					got = append(got, d.RuleID)
				}
			}
			t.Fatalf("%s: no %s from %s in ev.c (got %v):\n%s", it.Guideline, it.Rule, it.Gate, got, out)
		})
	}
}

// TestDeviationFixture (CP 2.11, Q39): a deviations/ directory in a Tier 0
// slice fails before any gate runs, with T-L0-DEVIATION-FORBIDDEN.
func TestDeviationFixture(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "negative", "77_deviation_dir"), workDir)
	for _, phase := range []string{"contract", "verify"} {
		code, rep, raw := runTartarusJSON(t, bin, "check", workDir, "--phase", phase, "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("%s: expected failure:\n%s", phase, raw)
		}
		assertFinding(t, rep, planted{"L0-manifest", "T-L0-DEVIATION-FORBIDDEN", "", 0, `deviations/ directory`})
	}
}

// assertRecursionDiags (CP 7.7) checks a recursion fixture's report: the direct
// case and both halves of the mutual case are reported on gate, each with the
// t_vec worklist hint.
func assertRecursionDiags(t *testing.T, rep diag.Report, gate string) {
	t.Helper()
	seen := map[string]bool{}
	for _, d := range rep.Diagnostics {
		if d.Gate != gate || d.RuleID != "T-L1-NO-RECURSION" {
			continue
		}
		if !strings.Contains(d.Hint, "t_vec") || !strings.Contains(d.Hint, "--type-header") {
			t.Errorf("recursion hint does not name the t_vec worklist: %q", d.Hint)
		}
		for _, fn := range []string{"rec_sum", "rec_even", "rec_odd", "qrec_depth", "qrec_even", "qrec_odd"} {
			if strings.Contains(d.Message, "'"+fn+"'") {
				seen[strings.TrimPrefix(fn, "q")] = true
			}
		}
	}
	direct := seen["rec_sum"] || seen["rec_depth"]
	if !direct || !seen["rec_even"] || !seen["rec_odd"] {
		t.Fatalf("missing direct or mutual recursion diagnostic (seen %v): %+v", seen, rep.Diagnostics)
	}
}

// TestOsFixturesE2E (CP 7.12): core/t_os on the lanes `check core/t_os` does
// not reach (a freestanding slice runs LEON3, never SPARC user) and the real
// halt on every guest. testdata/os_hosted_ok round-trips a temporary file on
// SPARC user (posix backend) and ends through _exit; on DOS the uart backend
// refuses files and ends through t_rt_halt. testdata/os_bare_ok does the same
// on bare-metal LEON3. Each test returns 1 if t_os_halt(&os, 0) ever came
// back, so a pass means the halt ended the program with status 0. The
// fixtures are run one lane gate at a time: the halt ends the program before
// a coverage profile is written, so L4-coverage cannot be asked of them.
func TestOsFixturesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	// CP 7.13: the profile case links the generated write binding
	// (core/t_os/t_os_sys_write_sys.c into arch/linux/t_os_sys.sparc.S, CP
	// 8.21b) in place of the libc wrapper and
	// runs the fixture under qemu-sparc32plus.
	cases := []struct{ fixture, gate, profile string }{
		{"os_hosted_ok", "L3-sparc-user", ""},
		{"os_hosted_ok", "L3-sparc-user", "lane_nodecl_write"},
		// CP 7.13e: the same on 64-bit SPARC under qemu-sparc64, the
		// profile case through arch/linux/t_os_sys.sparc64.S.
		{"os_hosted_ok", "L3-sparc64-user", ""},
		{"os_hosted_ok", "L3-sparc64-user", "lane_nodecl_write"},
		{"os_hosted_ok", "L2-dos", ""},
		{"os_bare_ok", "L3-sparc-leon3", ""},
	}
	for _, tc := range cases {
		name := tc.fixture + "/" + tc.gate
		if tc.profile != "" {
			name += "/" + tc.profile
		}
		t.Run(name, func(t *testing.T) {
			// Mirror the repository layout so ../../core/t_os resolves.
			tmp := t.TempDir()
			workDir := filepath.Join(tmp, "testdata", tc.fixture)
			copyDir(t, filepath.Join(root, "testdata", tc.fixture), workDir)
			depDir := filepath.Join(tmp, "core", "t_os")
			copyLockedSlice(t, fixture(root, "core", "t_os"), depDir)
			copyLockedSlice(t, fixture(root, "core", "t_u64"), filepath.Join(tmp, "core", "t_u64"))
			copyLockedSlice(t, fixture(root, "core", "t_f64"), filepath.Join(tmp, "core", "t_f64"))
			m, err := contract.LoadManifest(workDir)
			if err != nil {
				t.Fatal(err)
			}
			lf, err := contract.ComputeLock(workDir, m)
			if err != nil {
				t.Fatal(err)
			}
			if err := contract.WriteLock(workDir, lf); err != nil {
				t.Fatal(err)
			}
			args := []string{"check", workDir, "--phase", "verify", "--only", tc.gate, "--image", image, "--json"}
			if tc.profile != "" {
				args = append(args, "--lane-profile", filepath.Join(root, "testdata", tc.profile))
			}
			code, rep, raw := runTartarusJSON(t, bin, args...)
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("want %s %s to pass, got code=%d:\n%s", tc.fixture, tc.gate, code, raw)
			}
			if tc.profile != "" && !strings.Contains(rep.LaneProfile, "os_decl.write=thunk") {
				t.Fatalf("report does not name the lane profile: %q", rep.LaneProfile)
			}
			for _, g := range rep.Gates {
				if g.Name == tc.gate {
					if g.Status != diag.StatusPass {
						t.Fatalf("%s %s:\n%s", tc.gate, g.Status, raw)
					}
					t.Logf("%s: %s", tc.gate, g.Summary)
					return
				}
			}
			t.Fatalf("no %s gate in report:\n%s", tc.gate, raw)
		})
	}
}

// TestOsThunksSparcE2E (CP 7.13, reviews A2 and B9): with every OS
// function marked thunk, L3-sparc-user assembles every sparc thunk
// (arch/linux/t_os_sys_<fn>.sparc.S) into core/t_os and runs both test
// programs under qemu-sparc32plus: test_t_os.c through the posix backend,
// and test_t_os_trace.c, which calls every seam function, checks each
// result and must end with t_os_sys_exit(3). core/t_os is freestanding, so
// its own SPARC gate is L3-sparc-leon3 (the uart backend, where the trace
// does not run); the copy here is declared hosted and locked afresh, which
// moves its SPARC gate to the posix sparc-user lane. The profile run
// consumes no attempt and leaves the state file and assert_sites.json
// untouched. CP 7.13e: the same on L3-sparc64-user with the fourteen sparc64
// thunks (arch/linux/t_os_sys_<fn>.sparc64.S) under qemu-sparc64.
func TestOsThunksSparcE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	for _, userGate := range []string{"L3-sparc-user", "L3-sparc64-user"} {
		t.Run(userGate, func(t *testing.T) { osThunksSparcE2E(t, userGate) })
	}
}

func osThunksSparcE2E(t *testing.T, userGate string) {
	bin, image, root := requireE2E(t)
	dir := filepath.Join(t.TempDir(), "t_os")
	copyOsSlice(t, root, dir)
	mpath := filepath.Join(dir, contract.ManifestFilename)
	mraw, err := os.ReadFile(mpath)
	if err != nil {
		t.Fatal(err)
	}
	var mm map[string]any
	if err := json.Unmarshal(mraw, &mm); err != nil {
		t.Fatal(err)
	}
	mm["env"] = "hosted"
	mout, err := json.MarshalIndent(mm, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mpath, append(mout, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	profile := t.TempDir()
	table := map[string]string{"lane": "lane_all_thunk", "comment": "every function a thunk (TestOsThunksSparcE2E)"}
	for _, f := range lanes.OSDeclFuncs {
		table[f.Name] = lanes.OSDeclThunk
	}
	raw, err := json.Marshal(table)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profile, "os_decls.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	stateBefore, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename))
	sitesBefore, _ := os.ReadFile(filepath.Join(dir, "assert_sites.json"))
	code, rep, out := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", userGate,
		"--image", image, "--lane-profile", profile, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("want %s to pass with every function a thunk, got code=%d:\n%s", userGate, code, out)
	}
	for _, f := range lanes.OSDeclFuncs {
		if !strings.Contains(rep.LaneProfile, lanes.OSDeclFactPrefix+f.Name+"=thunk") {
			t.Fatalf("report lane_profile %q lacks %s=thunk", rep.LaneProfile, f.Name)
		}
	}
	found := false
	for _, g := range rep.Gates {
		if g.Name != userGate {
			continue
		}
		found = true
		if g.Status != diag.StatusPass || !strings.Contains(g.Summary, "test_t_os_trace.c") ||
			!strings.Contains(g.Summary, "test_t_os_fp.c") {
			t.Fatalf("%s %s, summary %q: want a pass that ran the trace and FP rounding programs", userGate, g.Status, g.Summary)
		}
		t.Logf("%s: %s", userGate, g.Summary)
	}
	if !found {
		t.Fatalf("no %s gate in report:\n%s", userGate, out)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename)); string(after) != string(stateBefore) {
		t.Fatal("a --lane-profile run changed the state file")
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "assert_sites.json")); string(after) != string(sitesBefore) {
		t.Fatal("a --lane-profile run rewrote assert_sites.json")
	}
}

// mirrorOsFixture copies testdata/<rel> under a temp root that mirrors the
// repository (so its relative core/t_os dependency resolves), copies
// core/t_os with its committed lock, optionally edits the fixture's
// manifest, and locks the fixture. It returns the fixture's directory.
func mirrorOsFixture(t *testing.T, root, rel string, edit func(map[string]any)) string {
	t.Helper()
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "testdata", filepath.FromSlash(rel))
	copyDir(t, filepath.Join(root, "testdata", filepath.FromSlash(rel)), workDir)
	depDir := filepath.Join(tmp, "core", "t_os")
	copyLockedSlice(t, fixture(root, "core", "t_os"), depDir)
	copyLockedSlice(t, fixture(root, "core", "t_u64"), filepath.Join(tmp, "core", "t_u64"))
	copyLockedSlice(t, fixture(root, "core", "t_f64"), filepath.Join(tmp, "core", "t_f64"))
	if edit != nil {
		mpath := filepath.Join(workDir, "tartarus.json")
		raw, err := os.ReadFile(mpath)
		if err != nil {
			t.Fatal(err)
		}
		var mm map[string]any
		if err := json.Unmarshal(raw, &mm); err != nil {
			t.Fatal(err)
		}
		edit(mm)
		out, err := json.MarshalIndent(mm, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mpath, append(out, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}
	return workDir
}

// mirrorSpillFixture (CP 7.19) copies testdata/<rel> under a temp root that
// mirrors the repository, with the paging and spill core slices its deps
// and spill deps name (each with its committed lock), and locks the fixture.
func mirrorSpillFixture(t *testing.T, root, rel string) string {
	t.Helper()
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "testdata", filepath.FromSlash(rel))
	copyDir(t, filepath.Join(root, "testdata", filepath.FromSlash(rel)), workDir)
	for _, s := range []string{"t_u64", "t_f64", "t_os", "t_page", "t_atomic", "t_page_policy", "t_spill"} {
		copyLockedSlice(t, fixture(root, "core", s), filepath.Join(tmp, "core", s))
	}
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatal(err)
	}
	lf.LockedAt = negativeFixtureTime
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatal(err)
	}
	return workDir
}

// TestTestProgramsE2E (CP 7.13b) runs full check on testdata/test_programs_ok:
// its posix-only program, which ends the process with status 3, passes every
// gate on the lanes that select it; L4-coverage counts both programs (100%
// of functions, t_tp_add once although both programs link it); diff-exec
// compares each program on its own lanes; the uart lanes run only
// test_tp.c. Negative fixture 101 (test_exit 0) fails with T-TEST-EXIT on
// the lane gates that run the program and on no other.
func TestTestProgramsE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	gatesOf := func(rep diag.Report) map[string]diag.GateResult {
		out := map[string]diag.GateResult{}
		for _, g := range rep.Gates {
			out[g.Name] = g
		}
		return out
	}

	t.Run("test_programs_ok", func(t *testing.T) {
		dir := mirrorOsFixture(t, root, "test_programs_ok", nil)
		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("test_programs_ok verify failed (exit=%d):\n%s", code, raw)
		}
		g := gatesOf(rep)
		for _, name := range []string{"L4-coverage", "L4-diff-exec", "L2-dos", "L3-sparc-user", "L3-sparc64-user", "L4-gcc-O2", "L4-asan-ubsan"} {
			t.Logf("%s: %s %s", name, g[name].Status, g[name].Summary)
		}
		if cov := g["L4-coverage"]; cov.Status != diag.StatusPass || !strings.HasPrefix(cov.Summary, "functions 2/2 (100.0%)") {
			t.Errorf("L4-coverage must count both programs, t_tp_add once: %+v", cov)
		}
		de := g["L4-diff-exec"].Summary
		halt := de[strings.Index(de, "test_tp_halt.c:"):]
		if !strings.Contains(de, "test_tp.c:") || !strings.Contains(de, "test_tp_halt.c:") ||
			!strings.Contains(de, "dos16") || strings.Contains(halt, "dos") || !strings.Contains(halt, "sparc") ||
			strings.Count(de, "sparc64-glibc") != 2 {
			t.Errorf("L4-diff-exec must compare each program on its own lanes: %q", de)
		}
		if dos := g["L2-dos"]; dos.Status != diag.StatusPass || !strings.HasPrefix(dos.Summary, "test_tp.c: ") {
			t.Errorf("L2-dos must run test_tp.c only: %+v", dos)
		}
		for _, name := range []string{"L3-sparc-user", "L3-sparc64-user", "L4-gcc-O2", "L4-asan-ubsan"} {
			if s := g[name]; s.Status != diag.StatusPass || !strings.HasPrefix(s.Summary, "2 test programs: ") {
				t.Errorf("%s must run both programs: %+v", name, s)
			}
		}
	})

	t.Run("101_test_exit_unmet", func(t *testing.T) {
		dir := mirrorOsFixture(t, root, "negative/101_test_exit_unmet", nil)
		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
		if code == 0 || rep.Status == diag.StatusPass {
			t.Fatalf("101 must fail:\n%s", raw)
		}
		byGate := map[string]bool{}
		for _, d := range rep.Diagnostics {
			if d.RuleID != "T-TEST-EXIT" {
				continue
			}
			if d.File != "test_tp_halt.c" || !strings.Contains(d.Message, "test_tp_halt.c ended with status 3; test_exit expects 0") {
				t.Errorf("T-TEST-EXIT names the program and both statuses: %+v", d)
			}
			byGate[d.Gate] = true
		}
		t.Logf("T-TEST-EXIT on: %v", byGate)
		for _, name := range []string{"L3-sparc-user", "L3-sparc64-user", "L4-gcc-O0", "L4-gcc-O2", "L4-clang-O2", "L4-asan-ubsan", "L4-musl", "L4-coverage", "L4-clang-O0", "L4-msan", "L4-tysan"} {
			if !byGate[name] {
				t.Errorf("no T-TEST-EXIT on %s", name)
			}
		}
		if byGate["L2-dos"] {
			t.Error("the uart lanes never run test_tp_halt.c")
		}
		if dos := gatesOf(rep)["L2-dos"]; dos.Status != diag.StatusPass {
			t.Errorf("L2-dos runs only test_tp.c and passes: %+v", dos)
		}
	})
}

// TestCoverageContinuous (CP 7.13b, in the image): L4-coverage counts a
// program that ends the process with _exit (continuous-mode profiling).
// The slice's only test reaches both functions and ends through
// t_os_halt; the default profile runtime would count 0 of 2.
func TestCoverageContinuous(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := mirrorOsFixture(t, root, "test_programs_ok", func(m map[string]any) {
		m["tests"] = []string{"test_tp_halt.c"}
	})
	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L4-coverage", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("L4-coverage on a program that ends with _exit failed (exit=%d):\n%s", code, raw)
	}
	for _, g := range rep.Gates {
		if g.Name == "L4-coverage" {
			t.Logf("L4-coverage: %s", g.Summary)
			if g.Status != diag.StatusPass || !strings.HasPrefix(g.Summary, "functions 2/2 (100.0%)") {
				t.Fatalf("want both functions counted: %+v", g)
			}
			return
		}
	}
	t.Fatalf("no L4-coverage gate:\n%s", raw)
}

// TestThunkSanitizerE2E (CP 7.13c, in the image): with every OS function a
// thunk (testdata/lane_all_thunk), the sanitizer gates whose runtime carries
// compiler-rt's system-call hooks link each thunk under its _raw name
// behind the generated wrapper arch/linux/san/t_os_sys_<fn>_san.c, pass
// core/t_os (L4-msan failed it before: a buffer the kernel filled read as
// uninitialised) and say which thunks they wrapped; L4-tysan, whose runtime
// has no hooks, and every non-sanitizer gate link the thunks unchanged.
// core/t_os is pure, so its L4-tsan does not run: a copy declared
// concurrent and locked afresh runs it. The negative fixture
// 103_thunk_read_overflow asks for 64 bytes into an 8-byte buffer through
// t_os_sys_read: L4-asan-ubsan must report the overflow from inside the
// read hook and name the test program.
func TestThunkSanitizerE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	profile := filepath.Join(root, "testdata", "lane_all_thunk")
	const wrapped = "wrapped 28 system-call entr(ies) in compiler-rt's system-call hooks: "

	// tOsCopy copies core/t_os, optionally edits its manifest, and locks it.
	tOsCopy := func(t *testing.T, edit func(map[string]any)) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "t_os")
		copyOsSlice(t, root, dir)
		if edit != nil {
			mpath := filepath.Join(dir, contract.ManifestFilename)
			raw, err := os.ReadFile(mpath)
			if err != nil {
				t.Fatal(err)
			}
			var mm map[string]any
			if err := json.Unmarshal(raw, &mm); err != nil {
				t.Fatal(err)
			}
			edit(mm)
			out, err := json.MarshalIndent(mm, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mpath, append(out, '\n'), 0644); err != nil {
				t.Fatal(err)
			}
		}
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteLock(dir, lf); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	// only runs one gate of dir, under the all-thunk profile when withProfile.
	only := func(t *testing.T, dir, gate string, withProfile bool) (int, diag.Report, diag.GateResult, string) {
		t.Helper()
		args := []string{"check", dir, "--phase", "verify", "--only", gate, "--image", image, "--json"}
		if withProfile {
			args = append(args, "--lane-profile", profile)
		}
		code, rep, raw := runTartarusJSON(t, bin, args...)
		var g diag.GateResult
		ok := false
		for _, r := range rep.Gates {
			if r.Name == gate {
				g, ok = r, true
			}
		}
		if !ok {
			t.Fatalf("no %s gate in the report:\n%s", gate, raw)
		}
		t.Logf("%s: %s: %s", gate, g.Status, g.Summary)
		return code, rep, g, raw
	}
	var thunkNames []string
	for _, f := range lanes.OSDeclFuncs {
		thunkNames = append(thunkNames, f.Name)
	}
	wantWrapped := func(t *testing.T, code int, g diag.GateResult, raw string) {
		t.Helper()
		if code != 0 || g.Status != diag.StatusPass {
			t.Fatalf("%s must pass, got code=%d %s %q:\n%s", g.Name, code, g.Status, g.Summary, raw)
		}
		// All four test programs link all 28 thunks (CP 9.11: 2 affinity calls
		// joined the 25; CP 9.16: gettid and tgkill took the place of kill),
		// each named once per program (CP 7.15: the signal handler files are not OS calls and are not
		// wrapped; CP 7.16: nor are the fp_get/fp_set register reads and writes).
		if want := wrapped + strings.Join(thunkNames, ", "); strings.Count(g.Summary, want) != 4 {
			t.Fatalf("%s must report %q for all four test programs, got %q", g.Name, want, g.Summary)
		}
		if !strings.Contains(g.Summary, "test_t_os_trace.c") {
			t.Errorf("%s must run the trace program, which calls every seam function: %q", g.Name, g.Summary)
		}
	}

	tOs := tOsCopy(t, nil)
	for _, gate := range []string{"L4-msan", "L4-asan-ubsan"} {
		t.Run("t_os/"+gate, func(t *testing.T) {
			code, _, g, raw := only(t, tOs, gate, true)
			wantWrapped(t, code, g, raw)
		})
	}
	t.Run("t_os_concurrent/L4-tsan", func(t *testing.T) {
		dir := tOsCopy(t, func(mm map[string]any) { mm["concurrency"] = "concurrent" })
		code, _, g, raw := only(t, dir, "L4-tsan", true)
		wantWrapped(t, code, g, raw)
	})
	t.Run("t_os/L4-tysan", func(t *testing.T) {
		code, _, g, raw := only(t, tOs, "L4-tysan", true)
		if code != 0 || g.Status != diag.StatusPass || !strings.Contains(g.Summary, "28 system-call entr(ies) linked without system-call hooks") ||
			strings.Contains(g.Summary, "wrapped") {
			t.Fatalf("L4-tysan must pass with the thunks unwrapped (its runtime has no hooks), got %s %q:\n%s", g.Status, g.Summary, raw)
		}
	})
	t.Run("t_os/L4-clang-O2", func(t *testing.T) {
		code, _, g, raw := only(t, tOs, "L4-clang-O2", true)
		// CP 8.21b (Path A): t_os has no assembly of its own; the runtime CPU
		// file is linked as for every slice, unwrapped and unreported.
		if code != 0 || g.Status != diag.StatusPass || strings.Contains(g.Summary, "system-call entr") {
			t.Fatalf("a non-sanitizer gate links the thunks unchanged and says nothing about hooks, got %s %q:\n%s", g.Status, g.Summary, raw)
		}
	})
	t.Run("t_os/L4-msan/shipped", func(t *testing.T) {
		code, _, g, raw := only(t, tOs, "L4-msan", false)
		// CP 8.21b: the CPU file's 28 entry labels all go behind the hooks;
		// the shipped lane's bindings call the 19 thunk-only ones (CP 7.17:
		// the socket calls and poll have no socket header in Tier 0; CP 9.11:
		// the affinity calls have no <sched.h> in Tier 0).
		const want = "wrapped 28 system-call entr(ies) in compiler-rt's system-call hooks: open, read, write, close, lseek, unlink, getpid, _exit, " +
			"clock_gettime, nanosleep, futex, rt_sigaction, gettid, tgkill, pipe2, socket, bind, listen, accept4, connect, sendto, recvfrom, shutdown, getsockopt, fcntl, poll, sched_getaffinity, sched_setaffinity"
		if code != 0 || g.Status != diag.StatusPass || strings.Count(g.Summary, want) != 4 {
			t.Fatalf("shipped lane must wrap the 28 entries for all four test programs, got %s %q:\n%s", g.Status, g.Summary, raw)
		}
	})

	t.Run("103_thunk_read_overflow", func(t *testing.T) {
		dir := mirrorOsFixture(t, root, "negative/103_thunk_read_overflow", nil)
		for _, withProfile := range []bool{true, false} {
			code, rep, g, raw := only(t, dir, "L4-asan-ubsan", withProfile)
			if code == 0 || rep.Status == diag.StatusPass || g.Status != diag.StatusFail {
				t.Fatalf("103 must fail L4-asan-ubsan (profile=%v):\n%s", withProfile, raw)
			}
			found := false
			for _, d := range rep.Diagnostics {
				if d.Gate != "L4-asan-ubsan" || d.RuleID != "T-L4-ASAN-UBSAN" {
					continue
				}
				found = true
				if !strings.Contains(d.Message, "stack-buffer-overflow") || !strings.Contains(d.Message, "test_tro_read.c") {
					t.Errorf("profile=%v: the diagnostic must report a stack-buffer-overflow and name test_tro_read.c: %+v", withProfile, d)
				}
				// Under the profile the report comes from the read hook the
				// wrapper calls, not from a C-library interceptor.
				// The trace runs from the test's call to t_os_sys_read. Under
				// the profile it passes through the generated wrapper and is
				// reported by the read hook, not by a C-library interceptor.
				// CP 8.16: the runtime's own frames (the hook included) stay in
				// related[]; the location is the first slice frame, the test's call.
				inWrapper, inHook := false, false
				for _, r := range d.Related {
					if strings.HasSuffix(r.File, "arch/linux/san/t_os_sys_k_san.c") { // CP 8.21b: the one wrapper file
						inWrapper = true
					}
					if strings.Contains(r.File, "sanitizer_common_syscalls") {
						inHook = true
					}
				}
				if d.File != "test_tro_read.c" {
					t.Errorf("profile=%v: the location must be the test's call in test_tro_read.c, got %s:%d", withProfile, d.File, d.Line)
				}
				if inWrapper != withProfile || inHook != withProfile {
					t.Errorf("profile=%v: reported through the wrapper = %v, from %s; the system-call hook must report it exactly under the profile: %+v",
						withProfile, inWrapper, d.File, d.Related)
				}
			}
			if !found {
				t.Fatalf("no T-L4-ASAN-UBSAN diagnostic (profile=%v):\n%s", withProfile, raw)
			}
			// CP 8.21b: every build that links a binding wraps the CPU file's
			// 28 entries, and the shipped lane always links some (the
			// thunk-only calls), so both runs report the wrapping; which path
			// read takes (hook or C-library interceptor) is checked above.
			if !strings.Contains(g.Summary, wrapped) {
				t.Errorf("profile=%v: the failing gate must say which entries it wrapped: %q", withProfile, g.Summary)
			}
		}
	})
}

// TestKernelLanesE2E (CP 7.13d, in the image): gate L3-kernel runs a
// slice's selected test programs on the real Linux kernels the image builds
// from source, one row per kernel ABI per CPU family: sparc-kernel (a
// sparc64 kernel on sun4u running our 32-bit SPARC programs), i386-kernel
// and (CP 7.13e) sparc64-kernel, the same sun4u kernel running native
// 64-bit SPARC programs. core/t_os calls the OS, so a freshly locked copy
// passes on every row, test_t_os_trace.c included, which ends with t_os_sys_exit(3)
// and its declared test_exit. The all-thunk profile runs our generated
// thunks on the real kernels, and the rows' traces join L4-diff-exec. A
// declared test_exit the program does not meet is T-TEST-EXIT on each row.
// A pure-computation slice is skipped with the reason.
func TestKernelLanesE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	rows := lanes.KernelLanes()
	if len(rows) != 3 || rows[0].Name != lanes.LaneSPARCKernel || rows[1].Name != lanes.LaneI386Kernel ||
		rows[2].Name != lanes.LaneSPARC64Kernel {
		t.Fatalf("expected the sparc-kernel, i386-kernel and sparc64-kernel rows, got %d", len(rows))
	}
	// CP 7.13e: no second sparc64 kernel; the two SPARC rows boot one image.
	if rows[2].Kernel.Image != rows[0].Kernel.Image || rows[2].Kernel.TraceArch == rows[0].Kernel.TraceArch {
		t.Fatalf("sparc64-kernel must boot sparc-kernel's image under its own trace arch: %+v", rows[2].Kernel)
	}
	profile := filepath.Join(root, "testdata", "lane_all_thunk")

	// lockedSlice copies a repository slice (copyDir copies no lock),
	// optionally edits its manifest, and locks it afresh.
	lockedSlice := func(t *testing.T, rel string, edit func(map[string]any)) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), filepath.Base(rel))
		if rel == "core/t_os" {
			copyOsSlice(t, root, dir)
		} else {
			copyDir(t, fixture(root, rel), dir)
		}
		if edit != nil {
			mpath := filepath.Join(dir, contract.ManifestFilename)
			raw, err := os.ReadFile(mpath)
			if err != nil {
				t.Fatal(err)
			}
			var mm map[string]any
			if err := json.Unmarshal(raw, &mm); err != nil {
				t.Fatal(err)
			}
			edit(mm)
			out, err := json.MarshalIndent(mm, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mpath, append(out, '\n'), 0644); err != nil {
				t.Fatal(err)
			}
		}
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteLock(dir, lf); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	// run checks dir with extra flags and returns the report and its
	// L3-kernel gate.
	run := func(t *testing.T, dir string, extra ...string) (int, diag.Report, diag.GateResult, string) {
		t.Helper()
		args := append([]string{"check", dir, "--phase", "verify", "--image", image, "--json"}, extra...)
		code, rep, raw := runTartarusJSON(t, bin, args...)
		for _, g := range rep.Gates {
			if g.Name == "L3-kernel" {
				t.Logf("L3-kernel: %s: %s", g.Status, g.Summary)
				return code, rep, g, raw
			}
		}
		t.Fatalf("no L3-kernel gate in the report:\n%s", raw)
		return 0, diag.Report{}, diag.GateResult{}, ""
	}
	// wantBothRows: a passing gate names each row with the kernel that
	// booted (its own uname release, the one the registry pins), its
	// machine, and all four of core/t_os's test programs.
	wantBothRows := func(t *testing.T, g diag.GateResult) {
		t.Helper()
		parts := strings.Split(g.Summary, "; ")
		if len(parts) != len(rows) {
			t.Fatalf("L3-kernel summary has %d rows, want %d: %q", len(parts), len(rows), g.Summary)
		}
		for i, row := range rows {
			want := row.Name + ": Linux " + row.Kernel.Release + " ("
			machine := " on " + row.Emulator + " " + strings.Join(row.Kernel.Machine, " ") + ", 4 test program(s), boot and run "
			if !strings.HasPrefix(parts[i], want) || !strings.Contains(parts[i], machine) {
				t.Errorf("row %d: got %q, want %q ... %q", i, parts[i], want, machine)
			}
		}
	}

	t.Run("t_os", func(t *testing.T) {
		dir := lockedSlice(t, "core/t_os", nil)
		code, rep, g, raw := run(t, dir, "--only", "L3-kernel")
		if code != 0 || rep.Status != diag.StatusPass || g.Status != diag.StatusPass {
			t.Fatalf("want L3-kernel to pass on core/t_os, got code=%d %s:\n%s", code, g.Status, raw)
		}
		wantBothRows(t, g)
	})

	t.Run("t_os_all_thunk", func(t *testing.T) {
		// One run for both gates: L4-diff-exec compares the traces of its
		// own run. --no-formal leaves out L5-cbmc only; such a report is
		// never a pass, so the two gates are judged, not the exit code.
		dir := lockedSlice(t, "core/t_os", nil)
		_, rep, g, raw := run(t, dir, "--no-formal", "--lane-profile", profile)
		if g.Status != diag.StatusPass {
			t.Fatalf("L3-kernel must pass with every OS function a thunk, got %s %q:\n%s", g.Status, g.Summary, raw)
		}
		wantBothRows(t, g)
		if !strings.Contains(rep.LaneProfile, "os_decl.write=thunk") {
			t.Fatalf("report lane_profile %q lacks os_decl.write=thunk", rep.LaneProfile)
		}
		var de diag.GateResult
		for _, x := range rep.Gates {
			if x.Name == "L4-diff-exec" {
				de = x
			}
		}
		if de.Status != diag.StatusPass {
			t.Fatalf("L4-diff-exec must pass with the kernel rows' traces, got %q %q:\n%s", de.Status, de.Summary, raw)
		}
		for _, row := range rows {
			if !strings.Contains(de.Summary, row.Kernel.TraceArch) {
				t.Errorf("L4-diff-exec does not compare the %s trace (%s): %q", row.Name, row.Kernel.TraceArch, de.Summary)
			}
		}
		if !strings.Contains(de.Summary, "matched across") {
			t.Errorf("L4-diff-exec summary: %q", de.Summary)
		}
		if !strings.HasPrefix(de.Summary, "4 test programs: ") || strings.Contains(de.Summary, "(unlabelled)") {
			t.Errorf("L4-diff-exec should report only the four test programs (CP 7.16 adds test_t_os_fp.c, CP 9.16 test_t_os_signal.c): %q", de.Summary)
		}
	})

	t.Run("wrong_exit", func(t *testing.T) {
		// The trace test ends with t_os_sys_exit(3); this copy declares 7,
		// so each row reports one T-TEST-EXIT and the gate fails.
		dir := lockedSlice(t, "core/t_os", func(mm map[string]any) {
			mm["test_exit"] = map[string]any{"test_t_os_trace.c": 7}
		})
		code, rep, g, raw := run(t, dir, "--only", "L3-kernel")
		if code == 0 || rep.Status != diag.StatusFail || g.Status != diag.StatusFail {
			t.Fatalf("want L3-kernel to fail with test_exit 7, got code=%d %s %q:\n%s", code, g.Status, g.Summary, raw)
		}
		perRow := map[string]int{}
		for _, d := range rep.Diagnostics {
			if d.Gate != "L3-kernel" {
				continue
			}
			if d.RuleID != "T-TEST-EXIT" || d.File != "test_t_os_trace.c" ||
				!strings.Contains(d.Message, "test_t_os_trace.c ended with status 3; test_exit expects 7") {
				t.Errorf("unexpected L3-kernel diagnostic: %+v", d)
				continue
			}
			for _, row := range rows {
				if strings.HasPrefix(d.Message, "["+row.Name+"] ") {
					perRow[row.Name]++
				}
			}
		}
		for _, row := range rows {
			if perRow[row.Name] != 1 {
				t.Errorf("want one T-TEST-EXIT for %s, got %d:\n%s", row.Name, perRow[row.Name], raw)
			}
		}
	})

	t.Run("pure", func(t *testing.T) {
		// core/t_cscan calls no OS function: nothing is built or booted.
		dir := lockedSlice(t, "core/t_cscan", nil)
		_, _, g, raw := run(t, dir, "--only", "L3-kernel")
		if g.Status != diag.StatusSkipped || !strings.HasPrefix(g.Summary, "skipped (no OS-calling code:") ||
			!strings.Contains(g.Summary, "os_backend posix") {
			t.Fatalf("L3-kernel must skip a pure slice with the reason, got %s %q:\n%s", g.Status, g.Summary, raw)
		}
	})
}

// TestOnlyIsTheFullVerdictE2E (CP 9.13b): `check --only <gate>` runs only what
// the gate needs, and says of the gate what the full verify says: status,
// size rows, summary and findings. The slices cover both SPARC lanes, a
// size, a trace, an oracle and a Layer 1 finding that fail.
func TestOnlyIsTheFullVerdictE2E(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	built := []string{"L4-size", "L4-diff-exec"}
	var layer1 []string
	for _, g := range gates.VerifyGateNames {
		if strings.HasPrefix(g, "L1-") {
			layer1 = append(layer1, g)
		}
	}
	for _, c := range []struct {
		name, fails string
		gates       []string
	}{
		{"33_size_budget", "L4-size", built},
		{"19_endian_divergence", "L4-diff-exec", built},
		{"24_oracle_behavior_drift", "L4-diff-exec", built},
		{"129_stack_chain_hosted", "L1-tartarus-lint", append(layer1, built...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := negativeFixtureDir(t, bin, image, root, c.name, c.fails)
			said := func(rep diag.Report, gate string) string {
				var out []string
				for _, g := range rep.Gates {
					if g.Name == gate {
						// A replayed Layer 1 result carries the cache's mark.
						summary := strings.TrimSuffix(strings.TrimSuffix(g.Summary, "cached"), " (cached)")
						raw, err := json.Marshal(g.Sizes)
						if err != nil {
							t.Fatal(err)
						}
						out = append(out, fmt.Sprintf("%s %s %q %s", g.Name, g.Status, summary, raw))
					}
				}
				for _, d := range rep.Diagnostics {
					if d.Gate == gate {
						out = append(out, fmt.Sprintf("%s %s %s:%d %s", d.RuleID, d.Severity, d.File, d.Line, d.Message))
					}
				}
				return strings.Join(out, "\n")
			}
			_, full, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
			if !strings.Contains(said(full, c.fails), c.fails+" "+diag.StatusFail) {
				t.Fatalf("the full verify must fail %s:\n%s", c.fails, raw)
			}
			for _, gate := range c.gates {
				code, only, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", gate, "--image", image, "--json")
				want := said(full, gate)
				if want == "" { // a gate this slice does not have
					want = gate + ` skipped "gate does not run for this slice (its env, triage or toolchain excludes it)" null`
				}
				if got := said(only, gate); got != want {
					t.Errorf("--only %s says\n%s\nthe full verify says\n%s", gate, got, want)
				}
				if (code != 0) != (gate == c.fails) {
					t.Errorf("--only %s: exit %d:\n%s", gate, code, raw)
				}
			}
		})
	}
}

// The native trace must survive the runner, invocation cache and CLI.
// Bare targets in the same verification are intentionally resident.
func TestPagingStateE2E(t *testing.T) {
	t.Parallel() // CP 9.13b: it was serial for no reason; it checks its own copy, and the run caps sandboxes (run_test.go)
	// CP 8.27a: core/t_spill with its committed lock and its dependencies,
	// copied: checked in place, it wrote its state into the repo, and every
	// Go package whose tests read core/ ran again after an E2E run.
	bin, image, root := requireE2E(t)
	tmp := t.TempDir()
	for _, s := range []string{"t_u64", "t_f64", "t_os", "t_page", "t_atomic", "t_page_policy", "t_spill"} {
		copyLockedSlice(t, fixture(root, "core", s), filepath.Join(tmp, "core", s))
	}
	code, rep, raw := runTartarusJSON(t, bin, "check", filepath.Join(tmp, "core", "t_spill"), "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass || rep.PagingState != "SPILL_ALLOWED" {
		t.Fatalf("expected hosted spill, code=%d report=%s", code, raw)
	}
}

// TestThreadCreationE2E (CP 9.13, Dir 5.3): verifies the positive t_threads
// client, foreign_quarantine informational reporting, the migrated C11 thread
// fixture, and core/t_threads itself.
func TestThreadCreationE2E(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	const rule = "T-L1-THREAD-CREATE"

	for _, rel := range []string{
		"testdata/threads_ok",
		"testdata/threads_quarantine",
		"testdata/c11_threads",
		"core/t_threads",
	} {
		t.Run(filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			mirror := t.TempDir()
			src := filepath.Join(root, rel)
			dir := filepath.Join(mirror, rel)
			mirrorFixtureDeps(t, root, mirror, src, map[string]bool{})
			copyDir(t, src, dir)
			if _, err := os.Stat(filepath.Join(dir, contract.LockFilename)); err != nil {
				lockDir(t, dir)
			}

			code, rep, raw := runTartarusJSON(t, bin, "check", dir,
				"--phase", "verify", "--image", image, "--json")
			if code != 0 || rep.Status != diag.StatusPass {
				t.Fatalf("%s failed:\n%s", rel, raw)
			}

			quarantine := rel == "testdata/threads_quarantine"
			info := false
			for _, d := range rep.Diagnostics {
				if d.RuleID == rule {
					if !quarantine || d.Severity != "info" ||
						d.Gate != "L1-quarantine-shell" ||
						d.File != "threads_quarantine.c" ||
						!strings.Contains(d.Message, "pthread_create") {
						t.Fatalf("unexpected creation finding: %+v", d)
					}
					info = true
				}
				if rel == "testdata/c11_threads" &&
					strings.HasPrefix(d.RuleID, "T-L1-MISRA-22-") {
					t.Fatalf("unexpected C11 thread finding: %+v", d)
				}
			}
			if quarantine && !info {
				t.Fatalf("missing informational creation finding:\n%s", raw)
			}

			gates := map[string]diag.GateResult{}
			for _, g := range rep.Gates {
				gates[g.Name] = g
			}
			for _, name := range []string{"L4-asan-ubsan", "L4-tsan"} {
				if gates[name].Status != diag.StatusPass {
					t.Fatalf("%s did not pass: %+v", name, gates[name])
				}
			}
			if rel == "testdata/threads_ok" || rel == "testdata/c11_threads" {
				g := gates["L4-coverage"]
				var fc, ft, lc, lt int
				n, err := fmt.Sscanf(g.Summary,
					"functions %d/%d (100.0%%), lines %d/%d",
					&fc, &ft, &lc, &lt)
				if g.Status != diag.StatusPass || err != nil || n != 4 ||
					ft == 0 || fc != ft || lt == 0 || lc*100 < lt*90 ||
					(rel == "testdata/c11_threads" && lc != lt) {
					t.Fatalf("insufficient production coverage: %+v", g)
				}
			}
		})
	}
}
