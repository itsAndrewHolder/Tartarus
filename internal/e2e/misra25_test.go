package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

type misra25ExpectRow struct {
	Slug string `json:"slug"`
	Kind string `json:"kind"`
	Dir  string `json:"dir,omitempty"`
	Rule string `json:"rule"`
	File string `json:"file"`
	Line int    `json:"line"`
	// Gate (CP 8.16) names the verify gate that must report Rule. Empty
	// means the L1-tartarus-lint pre-flight and keeps the historical match;
	// a named gate must itself fail. L1 gates run the --fast pre-flight, any
	// other gate runs alone in the verify phase (--only, as a gate's repro).
	Gate string `json:"gate,omitempty"`
	// Hint (CP 8.20) is text the neg finding's hint must contain: the
	// banned-library table's replacement for the facility.
	Hint string `json:"hint,omitempty"`
}

// gateName is the row's gate with the L1-tartarus-lint default applied.
func (r misra25ExpectRow) gateName() string {
	if g := strings.TrimSpace(r.Gate); g != "" {
		return g
	}
	return "L1-tartarus-lint"
}

// matches reports whether d is the row's expected finding.
func (r misra25ExpectRow) matches(d diag.Diagnostic) bool {
	return (r.Gate == "" || d.Gate == r.gateName()) && d.RuleID == r.Rule &&
		diag.CleanSlicePath(d.File) == diag.CleanSlicePath(r.File) && d.Line == r.Line
}

func (r misra25ExpectRow) fixtureDirName() string {
	if strings.TrimSpace(r.Dir) != "" {
		return r.Dir
	}
	return r.Kind
}

func lockSliceDir(t *testing.T, workDir string) {
	t.Helper()
	_ = os.Remove(filepath.Join(workDir, contract.LockFilename))
	_ = os.Remove(filepath.Join(workDir, contract.StateFilename))
	m, err := contract.LoadManifest(workDir)
	if err != nil {
		t.Fatalf("load manifest in %s: %v", workDir, err)
	}
	lf, err := contract.ComputeLock(workDir, m)
	if err != nil {
		t.Fatalf("compute lock in %s: %v", workDir, err)
	}
	if err := contract.WriteLock(workDir, lf); err != nil {
		t.Fatalf("write lock in %s: %v", workDir, err)
	}
}

// stageFixtureDeps copies the slices a misra25 fixture's manifest names in
// "deps" (each "../<name>") next to it under root, dependencies first, and
// locks each copy (CP 8.11b, generalising the CP 8.11 d4_14 staging). A
// dependency comes from testdata/misra25/<slug>/<name> when that stub exists,
// else from the real core/<name>. It returns true when anything was staged:
// the fixture then goes to root/slice so "../<name>" resolves.
func stageFixtureDeps(t *testing.T, repo, slug, fixture, root string) bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixture, contract.ManifestFilename))
	if err != nil {
		t.Fatalf("read fixture manifest %s: %v", fixture, err)
	}
	var m struct {
		Deps []string `json:"deps"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse fixture manifest %s: %v", fixture, err)
	}
	for _, d := range m.Deps {
		name := strings.TrimPrefix(filepath.ToSlash(d), "../")
		if name == "" || strings.Contains(name, "/") {
			t.Fatalf("fixture %s: dependency %q is not a sibling slice", fixture, d)
		}
		dst := filepath.Join(root, name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		src := filepath.Join(repo, "testdata", "misra25", slug, name)
		if _, err := os.Stat(filepath.Join(src, contract.ManifestFilename)); err != nil {
			src = filepath.Join(repo, "core", name)
		}
		copyDir(t, src, dst)
		stageFixtureDeps(t, repo, slug, dst, root)
		lockSliceDir(t, dst)
	}
	return len(m.Deps) > 0
}

// checkHeaderRulesApart (CP 9.13f): T-L1-C89-HEADER, T-M25-OS-CONFINE and
// T-L1-BANNED-HEADER never report the same #include line, in a source or in a
// test. The slice includes every kind of header, one on a line. A transcript
// lists findings; it cannot say that no line has two.
func checkHeaderRulesApart(t *testing.T, bin, image, root string) {
	t.Parallel()
	dir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "misra25", "c89_headers", "pos_c89"), dir)
	headers := []string{"stdint.h", "sys/../stdint.h", "/usr/include/stdint.h", "fenv.h", "wchar.h", "iconv.h", "pthread.h", "poll.h", "unistd.h",
		"sys/types.h", "errno.h", "stdio.h", "time.h", "string.h", "limits.h", "stddef.h"}
	var lines strings.Builder
	for _, h := range headers {
		fmt.Fprintf(&lines, "#include <%s>\n", h)
	}
	for _, f := range []string{"hdr.c", "test_hdr.c"} {
		p := filepath.Join(dir, f)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(lines.String()+string(raw)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lockSliceDir(t, dir)
	_, rep, out := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json", "--fast")
	rules := []string{"T-L1-C89-HEADER", "T-M25-OS-CONFINE", "T-L1-BANNED-HEADER"}
	byLine, seen := map[string]string{}, map[string]bool{}
	for _, d := range rep.Diagnostics {
		if !slices.Contains(rules, d.RuleID) || d.Line > len(headers) {
			continue
		}
		at := fmt.Sprintf("%s:%d", diag.CleanSlicePath(d.File), d.Line)
		if first, ok := byLine[at]; ok && first != d.RuleID {
			t.Errorf("%s is reported by %s and %s", at, first, d.RuleID)
		}
		byLine[at], seen[d.RuleID] = d.RuleID, true
	}
	for _, r := range rules {
		if !seen[r] {
			t.Errorf("no %s among the findings:\n%s", r, out)
		}
	}
}

// TestMisra25 (CP 8.1) is a Go E2E harness (not a static transcript: it is
// data-driven over testdata/misra25/expect.json, locks each copied fixture on
// the fly, runs neg fixtures twice to assert identical non-empty fingerprints,
// and checks structured fixes[] round-tripping).
func TestMisra25(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	expectPath := filepath.Join(root, "testdata", "misra25", "expect.json")
	raw, err := os.ReadFile(expectPath)
	if err != nil {
		t.Fatalf("read %s: %v", expectPath, err)
	}
	var rows []misra25ExpectRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("parse %s: %v", expectPath, err)
	}
	if len(rows) == 0 {
		t.Fatalf("%s has no rows", expectPath)
	}

	// Group by slug so subtests nest as TestMisra25/<slug>/<fixtureDirName>.
	var slugs []string
	bySlug := map[string][]misra25ExpectRow{}
	for _, r := range rows {
		if _, seen := bySlug[r.Slug]; !seen {
			slugs = append(slugs, r.Slug)
		}
		bySlug[r.Slug] = append(bySlug[r.Slug], r)
	}

	for _, slug := range slugs {
		slug := slug
		slugRows := bySlug[slug]
		t.Run(slug, func(t *testing.T) {
			t.Parallel()
			if slug == "r5_1" {
				t.Run("limit", func(t *testing.T) { checkExternalIdentifiers(t, image) })
			}
			if slug == "r11_4" {
				t.Run("conversions", func(t *testing.T) { checkPointerConversions(t, image) })
			}
			if slug == "r18_2_3" {
				t.Run("pointer_ops", func(t *testing.T) { checkPointerPairOps(t, image) })
			}
			if slug == "r18_6" {
				t.Run("escape_routes", func(t *testing.T) { checkR186EscapeRoutes(t, image) })
			}
			if slug == "d4_5" {
				t.Run("scopes", func(t *testing.T) { checkIdentifierScopes(t, image) })
			}
			if slug == "d4_6" {
				t.Run("declarations", func(t *testing.T) { checkSizedTypedefs(t, image) })
			}
			if slug == "essential" {
				t.Run("model", func(t *testing.T) { checkEssentialTypes(t, image) })
			}
			if slug == "conversions" {
				t.Run("probe", func(t *testing.T) { checkConversionDecays(t, image) })
			}
			if slug == "r17_13" {
				t.Run("probe", func(t *testing.T) { checkQualifiedFunctionTypes(t, image) })
			}
			if slug == "preproc" {
				t.Run("probe", func(t *testing.T) { checkPreprocessor(t, image) })
			}
			if slug == "r12_5" {
				t.Run("probe", func(t *testing.T) { checkSizeofParameters(t, image) })
			}
			if slug == "r13_2" {
				t.Run("probe", func(t *testing.T) { checkEvaluationOrder(t, image) })
			}
			if slug == "r4_1" {
				t.Run("probe", func(t *testing.T) { checkEscapeTokens(t, image) })
			}
			if slug == "unused" {
				t.Run("probe", func(t *testing.T) { checkUnusedEntities(t, image) })
			}
			if slug == "reserved" {
				t.Run("probe", func(t *testing.T) { checkReservedNames(t, image) })
			}
			if slug == "r21_18" {
				t.Run("probe", func(t *testing.T) { checkStringCounts(t, image) })
			}
			if slug == "r21_19_20" {
				t.Run("probe", func(t *testing.T) { checkLibraryResults(t, image) })
			}
			if slug == "r22_4_6" {
				t.Run("probe", func(t *testing.T) { checkStreams(t, image) })
			}
			if slug == "r22_2" {
				t.Run("probe", func(t *testing.T) { checkFreedMemory(t, image) })
			}
			if slug == "r19_1" {
				t.Run("probe", func(t *testing.T) { checkOverlap(t, image) })
			}
			if slug == "r21_15" {
				t.Run("probe", func(t *testing.T) { checkCopyArgumentTypes(t, image) })
			}
			if slug == "d4_8" {
				t.Run("uses", func(t *testing.T) { checkStructHidingUses(t, image) })
			}
			if slug == "d4_14" {
				t.Run("flow", func(t *testing.T) { checkBoundaryFlow(t, image) })
			}
			if slug == "c89_headers" {
				t.Run("one_finding_a_line", func(t *testing.T) { checkHeaderRulesApart(t, bin, image, root) })
			}
			if slug == "d4_15" {
				t.Run("float_boundaries", func(t *testing.T) { checkD415FloatBoundaries(t, image) })
			}
			for _, r := range slugRows {
				r := r
				dirName := r.fixtureDirName()
				t.Run(dirName, func(t *testing.T) {
					t.Parallel()
					workDir := t.TempDir()
					fixture := filepath.Join(root, "testdata", "misra25", r.Slug, dirName)
					if stageFixtureDeps(t, root, r.Slug, fixture, workDir) {
						workDir = filepath.Join(workDir, "slice")
					}
					copyDir(t, fixture, workDir)
					if r.Rule == "T-L0-MANIFEST" {
						code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "contract", "--json")
						for _, d := range rep.Diagnostics {
							if code != 0 && d.RuleID == r.Rule && strings.Contains(d.Message, "taint_sanitizers") && strings.Contains(d.Message, "missing_check") {
								return
							}
						}
						t.Fatalf("expected undeclared sanitizer rejection: %s", out)
					}
					lockSliceDir(t, workDir)

					gate := r.gateName()
					args := []string{"check", workDir, "--phase", "verify", "--image", image, "--json"}
					if strings.HasPrefix(gate, "L1-") {
						args = append(args, "--fast")
					} else {
						args = append(args, "--only", gate)
					}
					if dirName == "neg_contexts" {
						// Inspect every range before equal-symbol findings are grouped.
						args = append(args, "--assert-fixes")
					}
					code, rep, out := runTartarusJSON(t, bin, args...)

					if r.Kind == "pos" {
						if code != 0 || rep.Status != diag.StatusPass {
							t.Fatalf("pos fixture %s/%s failed (exit %d):\n%s", r.Slug, dirName, code, out)
						}
						for _, d := range rep.Diagnostics {
							if d.RuleID == r.Rule {
								t.Fatalf("pos fixture %s/%s unexpectedly reported %s:\n%s", r.Slug, dirName, r.Rule, out)
							}
						}
						if slug == "r21_18" {
							checkExactCountGates(t, bin, workDir, image)
						}
						if dirName == "pos_stream_ok_tier1" {
							checkOnlyStreamBan(t, bin, workDir, image)
						}
						if dirName == "pos_free_once_tier1" {
							checkOnlyAllocationBan(t, bin, workDir, image)
						}
						return
					}

					// neg fixture: must fail with r.Rule at r.File:r.Line and a
					// stable non-empty fingerprint across two runs.
					if code == 0 || rep.Status == diag.StatusPass {
						t.Fatalf("neg fixture %s/%s passed, expected failure with %s:\n%s", r.Slug, dirName, r.Rule, out)
					}
					var matched *diag.Diagnostic
					for i := range rep.Diagnostics {
						d := &rep.Diagnostics[i]
						if r.matches(*d) {
							matched = d
							break
						}
					}
					if matched == nil {
						t.Fatalf("neg fixture %s/%s missing %s at %s:%d:\n%s", r.Slug, dirName, r.Rule, r.File, r.Line, out)
					}
					if slug == "r21_18" && r.Gate != "" {
						want := "AddressSanitizer: stack-buffer-overflow"
						if gate == "L5-cbmc" {
							want = "memcpy destination region writeable"
							if matched.Tool != "cbmc" {
								t.Fatalf("expected CBMC, got %+v", matched)
							}
						}
						if !strings.Contains(matched.Message, want) {
							t.Fatalf("expected %q, got %+v", want, matched)
						}
						t.Log(matched.Tool, matched.Message)
					}
					if slug == "r22_2" && gate == "L4-asan-ubsan" && !strings.Contains(matched.Message, "attempting free on address which was not malloc") {
						t.Fatalf("expected ASan's invalid-free report, got %+v", matched)
					}
					if slug == "r19_1" && dirName == "neg_cbmc_overlap" {
						if matched.Tool != "cbmc" || !strings.Contains(matched.Message, "memcpy src/dst overlap") {
							t.Fatalf("expected CBMC's memcpy overlap property, got %+v", matched)
						}
						t.Log(matched.Message)
					}
					if slug == "r19_1" && dirName == "neg_memcpy_shift" {
						if len(matched.Fixes) != 1 || matched.Fixes[0].Replacement != "memmove" ||
							matched.Fixes[0].Applicability != diag.ApplicabilitySuggested {
							t.Fatalf("expected a suggested memmove edit, got %+v", matched.Fixes)
						}
					}
					if slug == "r4_1" {
						want := map[string]string{
							"neg_hex_runon":   "\"\\x2e\" \"Z\"",
							"neg_octal_runon": "\"\\012\" \"3\"",
						}[dirName]
						if len(matched.Fixes) != 1 || matched.Fixes[0].Replacement != want ||
							matched.Fixes[0].Applicability != diag.ApplicabilitySuggested {
							t.Fatalf("%s: want suggested split %q, got %+v", dirName, want, matched.Fixes)
						}
					}
					if r.Hint != "" && !strings.Contains(matched.Hint, r.Hint) {
						t.Fatalf("neg fixture %s/%s: %s hint %q does not name %q", r.Slug, dirName, r.Rule, matched.Hint, r.Hint)
					}
					if r.Gate != "" {
						failed := false
						for _, g := range rep.Gates {
							if g.Name == gate && g.Status == diag.StatusFail {
								failed = true
							}
						}
						if !failed {
							t.Fatalf("neg fixture %s/%s: gate %s did not fail:\n%s", r.Slug, dirName, gate, out)
						}
					}
					if slug == "r5_1" {
						if dirName == "neg_collision_at_31" && (len(matched.Related) != 1 || matched.Related[0].File != r.File || matched.Related[0].Line != 8) {
							t.Fatalf("missing related function declaration: %+v", matched)
						}
						for _, d := range rep.Diagnostics {
							if d.RuleID == "T-MISRA-5.1" && d.File == matched.File && d.Line == matched.Line {
								t.Fatalf("duplicate Cppcheck finding: %+v", d)
							}
						}
					}
					if slug == "d4_5" {
						if matched.Severity != "error" || len(matched.Fixes) != 0 {
							t.Fatalf("expected Dir 4.5 error without a fix: %+v", matched)
						}
						rel := matched.Related
						if len(rel) != 1 || rel[0].File != r.File || rel[0].Line != r.Line-1 || rel[0].Column <= 0 || !strings.Contains(matched.Hint, "whole word") {
							t.Fatalf("missing first spelling or rename hint: %+v", matched)
						}
					}
					if slug == "d4_6" {
						checkD46Finding(t, dirName, matched)
					}
					if matched.Fingerprint == "" {
						t.Fatalf("neg fixture %s/%s has empty fingerprint for %s:\n%s", r.Slug, dirName, r.Rule, out)
					}
					fp1 := matched.Fingerprint
					if r.Rule == "T-M25-D4-14" {
						kind := "array index"
						if dirName == "neg_copy_len" {
							kind = "copy length"
						}
						if !strings.Contains(matched.Message, "t_host_count") || !strings.Contains(matched.Message, kind) || !strings.Contains(matched.Hint, "capacity") {
							t.Fatalf("incomplete taint diagnostic: %+v", matched)
						}
					}

					if r.Rule == "T-M25-R11-4" {
						if matched.Severity != "error" || len(matched.Fixes) != 0 {
							t.Fatalf("expected Rule 11.4 error without a fix: %+v", matched)
						}
						for _, term := range []string{"linker-placed register struct", "fixmap", "handle or index", "t_bytes_t"} {
							if !strings.Contains(matched.Hint, term) {
								t.Fatalf("Rule 11.4 hint %q missing %q", matched.Hint, term)
							}
						}
					}
					if r.Rule == "T-M25-R18-2" || r.Rule == "T-M25-R18-3" {
						if matched.Severity != "error" || len(matched.Fixes) != 0 {
							t.Fatalf("expected %s error without a fix: %+v", r.Rule, matched)
						}
						if !strings.Contains(strings.ToLower(matched.Hint), "indices") {
							t.Fatalf("%s hint %q missing index guidance", r.Rule, matched.Hint)
						}
						if dirName == "neg_lt_unknown" && !strings.Contains(matched.Message, "unknown provenance") {
							t.Fatalf("%s message %q must name unknown provenance", r.Rule, matched.Message)
						}
					}
					if r.Rule == "T-M25-D4-15" {
						if matched.Severity != "error" || len(matched.Fixes) != 0 {
							t.Fatalf("expected %s error without a fix: %+v", r.Rule, matched)
						}
						if !strings.Contains(strings.ToLower(matched.Hint), "guard") {
							t.Fatalf("%s hint %q missing guard guidance", r.Rule, matched.Hint)
						}
					}
					if r.Rule == "T-M25-R18-6" {
						if matched.Severity != "error" || len(matched.Fixes) != 0 {
							t.Fatalf("expected %s error without a fix: %+v", r.Rule, matched)
						}
						if !strings.Contains(strings.ToLower(matched.Hint), "caller-supplied storage") ||
							!strings.Contains(strings.ToLower(matched.Hint), "index/handle") {
							t.Fatalf("%s hint %q missing caller-supplied storage / index guidance", r.Rule, matched.Hint)
						}
						switch dirName {
						case "neg_return":
							if !strings.Contains(matched.Message, "'buf'") || !strings.Contains(matched.Message, "return") {
								t.Fatalf("%s neg_return message %q missing object/route", r.Rule, matched.Message)
							}
						case "neg_out_param":
							if !strings.Contains(matched.Message, "'local_val'") || !strings.Contains(matched.Message, "'out'") {
								t.Fatalf("%s neg_out_param message %q missing object/param", r.Rule, matched.Message)
							}
						case "neg_global":
							if !strings.Contains(matched.Message, "'local_val'") || !strings.Contains(matched.Message, "'g_saved'") {
								t.Fatalf("%s neg_global message %q missing object/global", r.Rule, matched.Message)
							}
						}
					}
					if r.Rule == "T-M25-R11-11" {
						checkPointerFixes(t, dirName, rep.Diagnostics)
					}
					if r.Rule == "T-M25-R17-7" {
						checkR177Fixes(t, dirName, rep.Diagnostics)
					}
					if r.Rule == "T-M25-R19-3" {
						if !strings.Contains(matched.Message, "'u'") ||
							!strings.Contains(matched.Message, "'as_u32'") ||
							!strings.Contains(matched.Message, "'as_i32'") {
							t.Fatalf("T-M25-R19-3 message missing object/written/read names: %q", matched.Message)
						}
						if !strings.Contains(matched.Hint, "tagged-union") {
							t.Fatalf("T-M25-R19-3 hint missing tagged-union guidance: %q", matched.Hint)
						}
						if len(matched.Fixes) != 0 {
							t.Fatalf("T-M25-R19-3 expected no fixes, got %+v", matched.Fixes)
						}
					}
					if r.Rule == "T-L1-TAGGED-UNION" {
						if matched.Severity != "error" {
							t.Fatalf("T-L1-TAGGED-UNION severity = %q, want error", matched.Severity)
						}
						if matched.Hint == "" {
							t.Fatalf("T-L1-TAGGED-UNION missing hint on %s/%s", r.Slug, dirName)
						}
						if len(matched.Fixes) != 0 {
							t.Fatalf("T-L1-TAGGED-UNION expected no fixes, got %+v", matched.Fixes)
						}
					}

					if r.Rule == "T-M25-R0-0" {
						if len(matched.Fixes) != 1 {
							t.Fatalf("T-M25-R0-0 expected 1 structured fix, got %d:\n%s", len(matched.Fixes), out)
						}
						fx := matched.Fixes[0]
						if fx.ID != "T-M25-R0-0-rename" || fx.Replacement != "m25_example_ok" || fx.Applicability != diag.ApplicabilitySuggested {
							t.Fatalf("T-M25-R0-0 unexpected fix: %+v", fx)
						}
						if fx.Range.StartLine != r.Line || fx.Range.EndLine != r.Line || fx.Range.StartCol <= 0 || fx.Range.EndCol <= fx.Range.StartCol {
							t.Fatalf("T-M25-R0-0 unexpected fix range: %+v", fx.Range)
						}
					}

					if r.Rule == "T-L4-DIFF-DIVERGENCE" {
						// Only the two compilers' runs may show this conflict.
						code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
						if code != 0 || rep.Status != diag.StatusPass {
							t.Fatalf("%s has a static finding (exit %d):\n%s", dirName, code, out)
						}
						for _, lane := range []string{"gcc", "clang"} {
							if !strings.Contains(strings.ToLower(matched.Message), lane) {
								t.Fatalf("%s: message does not name %s: %q", dirName, lane, matched.Message)
							}
						}
					}

					// Second run must produce the exact same fingerprint (`--fast`
					// does not write .tartarus-state.json or consume retries).
					code2, rep2, out2 := runTartarusJSON(t, bin, args...)
					if code2 == 0 {
						t.Fatalf("second run on %s/%s passed unexpectedly:\n%s", r.Slug, dirName, out2)
					}
					fp2 := ""
					for _, d := range rep2.Diagnostics {
						if r.matches(d) {
							fp2 = d.Fingerprint
							break
						}
					}
					if fp2 != fp1 {
						t.Fatalf("fingerprint changed across runs for %s/%s: run1=%q run2=%q", r.Slug, dirName, fp1, fp2)
					}
				})
			}
		})
	}
}

// TestComplianceTierScopeE2E (CP 8.1) proves that tartarus-lint
// --compliance=tier0 runs both SCOPE_ALL (T-M25-R0-0) and SCOPE_TIER0
// (T-L1-SELFTEST-T0), while --compliance=tier1 skips SCOPE_TIER0 and keeps
// SCOPE_ALL active. Written as a Go test because it invokes tartarus-lint
// directly inside the sandbox under two compliance flags.
func TestComplianceTierScopeE2E(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)

	workDir := t.TempDir()
	src := `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "tartarus.h"

static t_u32 m25_example_bad(t_u32 x)
{
    t_assert(x <= 100U);
    return x + 1U;
}

static t_u32 m25_example_tier0_bad(t_u32 x)
{
    t_assert(x <= 100U);
    return m25_example_bad(x);
}

t_u32 scope_entry(t_u32 x)
{
    t_assert(x <= 100U);
    return m25_example_tier0_bad(x);
}
`
	if err := os.WriteFile(filepath.Join(workDir, "scope.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	runLint := func(tier string) []diag.Diagnostic {
		// RunToolInSandbox acquires a container-start slot internally; only
		// take a process-mode slot here to avoid double-acquiring at cap 2.
		release := acquireProcessSlot(t)
		defer release()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		stdout, stderr, runErr := docker.RunToolInSandbox(ctx, image, workDir,
			"tartarus-lint",
			"--mode=pure",
			"--env=freestanding",
			"--memory=no_alloc",
			"--slice-dir=/workspace/src",
			"--slice-name=scope",
			"--slice-mode=greenfield",
			"--compliance="+tier,
			"/workspace/src/scope.c",
			"--",
			"-std=c89",
			"-I/opt/tartarus/include/lanes/x86_64-gcc",
			"-I/opt/tartarus/include",
		)
		if ctx.Err() != nil {
			t.Fatalf("tier=%s RunToolInSandbox context error: %v (runErr=%v)\nstderr=%s", tier, ctx.Err(), runErr, stderr)
		}
		if strings.TrimSpace(stdout) == "" {
			t.Fatalf("tier=%s tartarus-lint returned empty stdout (runErr=%v)\nstderr=%s", tier, runErr, stderr)
		}
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", stdout)
		if err != nil {
			t.Fatalf("tier=%s ParseTartarusLintJSON: %v\nstdout=%s\nstderr=%s", tier, err, stdout, stderr)
		}
		return ds
	}

	hasRule := func(ds []diag.Diagnostic, id string) bool {
		for _, d := range ds {
			if d.RuleID == id {
				return true
			}
		}
		return false
	}

	ds0 := runLint("tier0")
	if !hasRule(ds0, "T-M25-R0-0") || !hasRule(ds0, "T-L1-SELFTEST-T0") {
		t.Fatalf("--compliance=tier0 expected both T-M25-R0-0 and T-L1-SELFTEST-T0, got: %+v", ds0)
	}

	ds1 := runLint("tier1")
	if !hasRule(ds1, "T-M25-R0-0") {
		t.Fatalf("--compliance=tier1 must still run SCOPE_ALL rule T-M25-R0-0, got: %+v", ds1)
	}
	if hasRule(ds1, "T-L1-SELFTEST-T0") {
		t.Fatalf("--compliance=tier1 must skip SCOPE_TIER0 rule T-L1-SELFTEST-T0, got: %+v", ds1)
	}
}

// TestC23ColumnRunsTartarusRulesOnly (CP 8.1, C23 QC) proves that on the C23
// slice (testdata/dialect_c23/), Tartarus-claim rules (e.g. T-L1-NO-RECURSION)
// still report while no MISRA-claim rule (T-M25-R0-0 or T-MISRA-*) appears.
// Written as a Go test because it mutates a temp copy of dialect_c23, locks it,
// and inspects Claim metadata on every returned diagnostic.
func TestC23ColumnRunsTartarusRulesOnly(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)

	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "dialect_c23"), workDir)
	d23Path := filepath.Join(workDir, "d23.c")
	orig, err := os.ReadFile(d23Path)
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(orig),
		"t_u32 d23_check(const t_u32 *ptr) {",
		`static t_u32 m25_example_bad(t_u32 x) {
    t_assert(x <= 1000U);
    return (x == 0U) ? 0U : m25_example_bad(x - 1U);
}

t_u32 d23_check(const t_u32 *ptr) {`,
		1)
	mutated = strings.Replace(mutated,
		"return limit;",
		"return m25_example_bad(limit);",
		1)
	if mutated == string(orig) {
		t.Fatal("failed to inject C23 test function into d23.c")
	}
	if err := os.WriteFile(d23Path, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	lockSliceDir(t, workDir)

	// Run full --phase verify (which applies the tier matrix so
	// L1-cppcheck-misra is skipped on c23_strict, unlike --fast) and stops
	// after L1 failure.
	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("expected C23 slice with recursion to fail, got pass:\n%s", out)
	}
	sawCppcheckSkipped := false
	for _, g := range rep.Gates {
		if g.Name == "L1-cppcheck-misra" && g.Status == diag.StatusSkipped {
			sawCppcheckSkipped = true
		}
	}
	if !sawCppcheckSkipped {
		t.Fatalf("expected L1-cppcheck-misra to be skipped on c23_strict:\n%s", out)
	}
	sawTartarus := false
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-L1-NO-RECURSION" {
			sawTartarus = true
		}
		doc, ok := diag.LookupRule(d.RuleID)
		if !ok {
			t.Fatalf("C23 slice emitted unregistered rule %s (fail closed):\n%s", d.RuleID, out)
		}
		if doc.Claim == diag.ClaimMisra {
			t.Fatalf("C23 slice emitted MISRA-claim rule %s (must never run on c23):\n%s", d.RuleID, out)
		}
	}
	if !sawTartarus {
		t.Fatalf("C23 slice did not report claim:tartarus rule T-L1-NO-RECURSION:\n%s", out)
	}
}

// TestC23ParseSmoke (CP 8.1, C23 QC) verifies that tartarus-lint parses a C23
// slice using nullptr, constexpr, typeof, _BitInt(33), [[maybe_unused]], and
// #embed with exit status 0, valid JSON, and no T-LINT-PARSE. Written as a Go
// test because it creates and locks an ephemeral C23 slice with an embedded
// binary payload and runs --only L1-tartarus-lint (Clang 20 supports #embed;
// container GCC 14 does not).
func TestC23ParseSmoke(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	atomics, err := os.ReadFile(filepath.Join(root, "testdata", "dialect_c23", "atomics_c23.c"))
	if err != nil {
		t.Fatal(err)
	}

	workDir := t.TempDir()
	files := map[string]string{
		"emb.bin":       "abc",
		"atomics_c23.c": string(atomics),
		"tartarus.json": `{
  "schema_version": 2,
  "tartarus_version": "` + version.Number + `",
  "name": "c23smoke",
  "purpose": "C23 parse smoke fixture for tartarus-lint (CP 8.1)",
  "unverified_boundary": "none",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "compliance": "c23_strict",
  "compliance_reason": "C23 parse smoke test covering nullptr, constexpr, typeof, _BitInt, attributes, and #embed",
  "concurrency": "pure",
  "env": "freestanding",
  "memory": "no_alloc",
  "header": "c23smoke.h",
  "sources": ["c23smoke.c", "atomics_c23.c"],
  "tests": ["test_c23smoke.c"],
  "formal_harnesses": []
}
`,
		"c23smoke.h": `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 parse smoke" */
#ifndef C23SMOKE_H
#define C23SMOKE_H

#include "tartarus.h"

/* Exercises C23 syntax in tartarus-lint. */
t_u32 c23smoke_eval(const t_u32 *ptr);

/* d4_8 (CP 8.14): complete here, used by pointer only in c23smoke.c. */
struct c23smoke_pair {
    [[maybe_unused]] t_u32 first;
    t_u32 second;
};

#endif
`,
		"c23smoke.c": `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 parse smoke" */
#include "c23smoke.h"

static const unsigned char c23smoke_bytes[] = {
#embed "emb.bin"
};

/* d4_6 (CP 8.13): _BitInt(N) carries its own width. */
struct c23smoke_wide {
    _BitInt(33) bits;
};

/* d4_8 (CP 8.14): shapes the struct-hiding walk must survive. */
enum c23smoke_kind : t_u8 { C23SMOKE_ONE = 1, C23SMOKE_TWO = 2 };

static t_u32 c23smoke_relay(const struct c23smoke_pair *pair)
{
    return (pair == nullptr) ? 0U : 1U;
}

static t_u32 c23smoke_shapes(void)
{
    t_u32 width = (t_u32)sizeof(typeof((union { t_u32 word; t_u8 byte; }){ 0U }));
    typeof_unqual(const struct c23smoke_pair) copy = { 1U, 2U };
    enum c23smoke_kind kind = C23SMOKE_TWO;
    return (width - 2U) + copy.second + (t_u32)kind + c23smoke_relay(nullptr);
}

t_u32 c23smoke_eval(const t_u32 *ptr)
{
    /* d4_5/neg_l1 must stay inactive under c23_strict. */
    [[maybe_unused]] t_u32 total = 1U;
    [[maybe_unused]] t_u32 tota1 = 2U;
    constexpr t_u32 k = 3U;
    typeof(k) base = k;
    _BitInt(33) wide = 1;
    /* d4_6 must stay inactive under c23_strict. */
    constexpr int limit = 4;
    struct c23smoke_wide field = { 1 };
    [[maybe_unused]] t_u32 head = (t_u32)c23smoke_bytes[0] + (t_u32)wide
        + (t_u32)field.bits + (t_u32)limit;
    t_assert(base == 3U);
    t_assert(c23smoke_shapes() == 6U);
    if (ptr == nullptr) {
        return base;
    }
    return (*ptr) + base;
}
`,
		"test_c23smoke.c": `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 parse smoke" */
#include "c23smoke.h"

int main(void)
{
    t_u32 v = c23smoke_eval(nullptr);
    t_assert(v == 3U);
    return (v == 3U) ? 0 : 1;
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(workDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lockSliceDir(t, workDir)

	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--only", "L1-tartarus-lint", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("C23 parse smoke failed (exit %d):\n%s", code, out)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-LINT-PARSE" || d.RuleID == "T-M25-D4-5" || d.RuleID == "T-M25-D4-6" ||
			d.RuleID == "T-M25-D4-8" || d.RuleID == "T-L1-MISRA-12-6" || d.RuleID == "T-L1-MISRA-11-10" {
			t.Fatalf("unexpected C23 parse smoke diagnostic:\n%s", out)
		}
	}
}

// TestCxxParseSmoke (CP 8.1, C++ users) verifies that tartarus-lint parses a
// cxx17_strict slice using classes, templates, namespaces, lambdas, and auto
// with exit status 0, valid JSON, and no T-LINT-PARSE. Written as a Go test
// because it extends a temp copy of testdata/dialect_cxx17 with lambda/auto
// constructs and locks it before running check --fast.
func TestCxxParseSmoke(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)

	workDir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", "dialect_cxx17"), workDir)
	cppPath := filepath.Join(workDir, "dcxx17.cpp")
	orig, err := os.ReadFile(cppPath)
	if err != nil {
		t.Fatal(err)
	}
	// Extend Accumulator::add to exercise auto + lambda alongside class,
	// template (clamp_val<t_u32>), and namespace (dcxx17).
	mutated := strings.Replace(string(orig),
		"    const t_u32 step = clamp_val<t_u32>(delta, 0U, room);",
		"    auto bound = [room](t_u32 d) noexcept { return clamp_val<t_u32>(d, 0U, room); };\n    const auto step = bound(delta);",
		1)
	if mutated == string(orig) {
		t.Fatal("failed to inject lambda/auto into dcxx17.cpp")
	}
	if err := os.WriteFile(cppPath, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	lockSliceDir(t, workDir)

	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify", "--fast", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("C++17 parse smoke failed (exit %d):\n%s", code, out)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatalf("C++17 parse smoke hit T-LINT-PARSE:\n%s", out)
		}
	}
}

// TestFix (CP 8.18) runs every machine-fix fixture: for each
// testdata/fix/<rule>, it copies before/, locks it, runs fix --apply, and
// requires the files to equal after/ byte for byte, the fast re-verify to
// pass, every edit to be <rule>'s, and the lock and the attempt count to stay
// unchanged. TestMachineFixRulesHaveFixtures (internal/fix) makes sure every
// machine-fix rule has such a fixture. A rule's ambiguous/ fixture, when
// present, must stay byte-identical and be listed under no_mechanical_fix.
// A suggested rule's fixture (CP 8.40, 15.7) must come through --apply
// unchanged, and its proposal must equal suggested.diff in both modes.
func TestFix(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	fixRoot := filepath.Join(root, "testdata", "fix")
	rules, err := os.ReadDir(fixRoot)
	if err != nil {
		t.Fatal(err)
	}
	read := func(t *testing.T, base, name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(base, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	attempts := func(t *testing.T, dir string) int {
		t.Helper()
		st, err := contract.LoadState(dir)
		if err != nil {
			t.Fatal(err)
		}
		return st.Attempts
	}
	for _, ent := range rules {
		rule := ent.Name()
		if doc, ok := diag.LookupRule(rule); ok && doc.FixKind == diag.FixKindSuggested {
			t.Run(rule, func(t *testing.T) {
				dir := t.TempDir()
				copyDir(t, filepath.Join(fixRoot, rule, "before"), dir)
				lockSliceDir(t, dir)
				sum := hashTree(t, dir)
				proposal := read(t, filepath.Join(fixRoot, rule), "suggested.diff")
				code, out := runTartarus(t, bin, "fix", dir, "--image", image)
				if code != 0 || !strings.Contains(out, "[suggested]") || !strings.Contains(out, proposal) ||
					!strings.Contains(out, "no machine fixes to apply") {
					t.Fatalf("dry run (exit %d) must print the proposal:\n%s\ngot:\n%s", code, proposal, out)
				}
				code, _, out = runTartarusJSON(t, bin, "fix", dir, "--apply", "--image", image, "--json")
				var result struct {
					Applied   bool
					Edits     []struct{}
					Suggested []struct {
						RuleID string `json:"rule_id"`
					}
					SuggestedDiff string `json:"suggested_diff"`
				}
				if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 || result.Applied ||
					len(result.Edits) != 0 || len(result.Suggested) != 1 || result.Suggested[0].RuleID != rule ||
					result.SuggestedDiff != proposal {
					t.Fatalf("fix --apply on a suggested fix (%v, exit %d):\n%s", err, code, out)
				}
				if hashTree(t, dir) != sum {
					t.Fatal("fix changed a file for a suggested fix")
				}
			})
			continue
		}
		t.Run(rule, func(t *testing.T) {
			before := filepath.Join(fixRoot, rule, "before")
			names, err := os.ReadDir(before)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			copyDir(t, before, dir)
			lockSliceDir(t, dir)
			lock := read(t, dir, contract.LockFilename)
			startAttempts := attempts(t, dir)
			code, _, out := runTartarusJSON(t, bin, "fix", dir, "--apply", "--image", image, "--json")
			var result struct {
				Applied  bool
				Reverify *diag.Report
				Edits    []struct {
					RuleID string `json:"rule_id"`
				}
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 || !result.Applied ||
				result.Reverify == nil || result.Reverify.Status != diag.StatusPass || len(result.Edits) == 0 {
				t.Fatalf("fix --apply or fast re-verification failed (%v, exit %d):\n%s", err, code, out)
			}
			for _, e := range result.Edits {
				if e.RuleID != rule {
					t.Fatalf("edit for %s, want only %s:\n%s", e.RuleID, rule, out)
				}
			}
			for _, n := range names {
				if got, want := read(t, dir, n.Name()), read(t, filepath.Join(fixRoot, rule, "after"), n.Name()); got != want {
					t.Fatalf("after %s mismatch: got %q, want %q", n.Name(), got, want)
				}
			}
			if read(t, dir, contract.LockFilename) != lock {
				t.Fatal("lock changed")
			}
			if got := attempts(t, dir); got != startAttempts {
				t.Fatalf("attempts changed: %d -> %d", startAttempts, got)
			}
		})
		ambiguous := filepath.Join(fixRoot, rule, "ambiguous")
		if _, err := os.Stat(ambiguous); err != nil {
			continue
		}
		t.Run(rule+"/ambiguous", func(t *testing.T) {
			dir := t.TempDir()
			copyDir(t, ambiguous, dir)
			lockSliceDir(t, dir)
			sum := hashTree(t, dir)
			code, _, out := runTartarusJSON(t, bin, "fix", dir, "--apply", "--image", image, "--json")
			var result struct {
				Applied bool
				Edits   []struct{}
				NoFix   []struct {
					RuleID string `json:"rule_id"`
					Line   int    `json:"line"`
				} `json:"no_mechanical_fix"`
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 || result.Applied ||
				len(result.Edits) != 0 || len(result.NoFix) == 0 {
				t.Fatalf("ambiguous fixture: want no edit and a no_mechanical_fix entry (%v, exit %d):\n%s", err, code, out)
			}
			for _, n := range result.NoFix {
				if n.RuleID != rule {
					t.Fatalf("no_mechanical_fix for %s, want %s:\n%s", n.RuleID, rule, out)
				}
			}
			if hashTree(t, dir) != sum {
				t.Fatal("fix changed the ambiguous fixture")
			}
		})
	}

	t.Run("T-M25-R17-7", func(t *testing.T) {
		dir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "misra25", "r17_7", "neg_status"), dir)
		lockSliceDir(t, dir)
		read := func(name string) string {
			t.Helper()
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		beforeC := read("r17_7.c")
		beforeLock := read(contract.LockFilename)

		// Dry-run human output must list the suggested fix and leave files untouched.
		dryCode, dryOut := runTartarus(t, bin, "fix", dir, "--image", image)
		if dryCode != 0 || !strings.Contains(dryOut, "[suggested]") ||
			!strings.Contains(dryOut, "T-M25-R17-7") ||
			!strings.Contains(dryOut, "+    (void)r17_7_step(out, x);") ||
			!strings.Contains(dryOut, "no machine fixes to apply") {
			t.Fatalf("dry-run fix unexpected output (exit %d):\n%s", dryCode, dryOut)
		}
		if read("r17_7.c") != beforeC || read(contract.LockFilename) != beforeLock {
			t.Fatal("dry-run fix modified files")
		}

		// --apply must NOT apply a suggested fix.
		code, _, out := runTartarusJSON(t, bin, "fix", dir, "--apply", "--image", image, "--json")
		var result struct {
			Applied bool
			Edits   []struct {
				RuleID string `json:"rule_id"`
			}
			Suggested []struct {
				RuleID string `json:"rule_id"`
			}
			SuggestedDiff string `json:"suggested_diff"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 ||
			result.Applied || len(result.Edits) != 0 || len(result.Suggested) != 1 ||
			result.Suggested[0].RuleID != "T-M25-R17-7" ||
			!strings.Contains(result.SuggestedDiff, "+    (void)r17_7_step(out, x);") {
			t.Fatalf("fix --apply on suggested fix unexpected result (%v, exit %d):\n%s", err, code, out)
		}
		if read("r17_7.c") != beforeC || read(contract.LockFilename) != beforeLock {
			t.Fatal("fix --apply modified a file for a suggested-only fix")
		}
	})
}

func checkR177Fixes(t *testing.T, name string, ds []diag.Diagnostic) {
	t.Helper()
	type wantFix struct {
		line int
		repl string
		app  string
		hint string
	}
	want := map[string][]wantFix{
		"neg_plain":  {{line: 13, repl: "(void)", app: diag.ApplicabilitySuggested, hint: "_status_t"}},
		"neg_status": {{line: 16, repl: "(void)", app: diag.ApplicabilitySuggested, hint: "r17_7_status_t"}},
		"neg_contexts": {
			{line: 14, repl: "(void)", app: diag.ApplicabilitySuggested, hint: "_status_t"},
			{line: 15, repl: "(void)", app: diag.ApplicabilitySuggested, hint: "_status_t"},
			{line: 18, repl: "", app: diag.ApplicabilityNone, hint: "_status_t"},
		},
	}[name]
	var got []diag.Diagnostic
	for _, d := range ds {
		if d.RuleID == "T-M25-R17-7" {
			got = append(got, d)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%s: got %d T-M25-R17-7 findings, want %d: %+v", name, len(got), len(want), got)
	}
	for i, w := range want {
		d := got[i]
		if d.Line != w.line {
			t.Fatalf("%s[%d]: line = %d, want %d (%+v)", name, i, d.Line, w.line, d)
		}
		if !strings.Contains(d.Hint, w.hint) || !strings.Contains(d.Hint, "(void)") {
			t.Fatalf("%s[%d]: hint %q missing %q or (void)", name, i, d.Hint, w.hint)
		}
		if len(d.Fixes) != 1 {
			t.Fatalf("%s[%d]: got %d fixes, want 1 (%+v)", name, i, len(d.Fixes), d)
		}
		fx := d.Fixes[0]
		if fx.ID != "T-M25-R17-7-void-cast" || fx.Replacement != w.repl || fx.Applicability != w.app {
			t.Fatalf("%s[%d]: unexpected fix %+v, want repl=%q app=%q", name, i, fx, w.repl, w.app)
		}
		if fx.Range.StartLine != w.line || fx.Range.EndLine != w.line || fx.Range.StartCol != fx.Range.EndCol || fx.Range.StartCol <= 0 {
			t.Fatalf("%s[%d]: expected zero-width insertion range on line %d, got %+v", name, i, w.line, fx.Range)
		}
	}
}

func checkPointerFixes(t *testing.T, name string, ds []diag.Diagnostic) {
	t.Helper()
	want := map[string][]string{
		"neg_if":       {"p != NULL"},
		"neg_not":      {"p == NULL"},
		"neg_logical":  {"p != NULL", "q == NULL"},
		"neg_macro":    {""},
		"neg_contexts": {"p != NULL", "p != NULL", "p != NULL", "p != NULL", "p != NULL", "p == NULL", "(p == NULL)", "(p = &fallback) != NULL", "(p == NULL)"},
	}[name]
	app := diag.ApplicabilityMachine
	if name == "neg_macro" {
		app = diag.ApplicabilityNone
	}
	n := 0
	for _, d := range ds {
		if d.RuleID != "T-M25-R11-11" {
			continue
		}
		if n >= len(want) || len(d.Fixes) != 1 || d.Fixes[0].Replacement != want[n] || d.Fixes[0].Applicability != app || d.Occurrences != 1 {
			t.Fatalf("%s: finding %d, want %v (%s), got %+v", name, n, want, app, d)
		}
		n++
	}
	if n != len(want) {
		t.Fatalf("%s: got %d findings, want %d", name, n, len(want))
	}
}

// Run the lint directly: some invalid conversions never reach a runnable
// slice, and raw zero is independently rejected by Rule 11.9.
func checkPointerConversions(t *testing.T, image string) {
	dir := t.TempDir()
	src := `#include <stddef.h>
#include <stdint.h>
#include <system.h>
enum number { one = 1 };
struct holder { int *p; };
void probe(int *p, enum number n, double d, int i) {
    (void)(uintptr_t)p;
    (void)(enum number)p;
    (void)(int *)n;
    (void)(struct holder){i};
    (void)(double)p;
    (void)(int *)d;
    p = d;
    d = p;
    p = i;
    i = p;
    p = 0;
    p = NULL;
    (void)(_Bool)p;
    (void)(int *)0;
    (void)(int *)(1 - 1);
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sys/system.h"), []byte("static int *device(void) { return (int *)42; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=freestanding", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0", "/workspace/src/probe.c",
		"--", "-std=c99", "-ffreestanding", "-isystem", "/workspace/src/sys")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint: %v, parse: %v, stderr: %s, stdout: %s", runErr, err, stderr, out)
	}
	seen := map[int]bool{}
	for _, d := range ds {
		if d.RuleID != "T-M25-R11-4" {
			continue
		}
		if filepath.Base(d.File) != "probe.c" || d.Line < 7 || d.Line > 16 || seen[d.Line] {
			t.Errorf("unexpected conversion: %+v", d)
		}
		seen[d.Line] = true
	}
	for line := 7; line <= 16; line++ {
		if !seen[line] {
			t.Errorf("missing conversion at probe.c:%d (output %s)", line, out)
		}
	}
}

// Run the lint directly over a broad Rules 18.2 / 18.3 matrix covering same-array
// and same-pointer offsets, local assignment tracking, loops, branch merges,
// parameters, function results, pointer loads, member bases, equality and NULL
// exclusions, and system headers.
func checkPointerPairOps(t *testing.T, image string) {
	dir := t.TempDir()
	src := `#include <stddef.h>
#include <t_sys_probe.h>
struct box { int arr[4]; int x; int y; int *p; };
static int g_a[4] = {1, 2, 3, 4};
static int g_b[4] = {5, 6, 7, 8};
static ptrdiff_t g_bad_init = &g_b[1] - &g_a[1]; /* line 6: R18-2 */
static ptrdiff_t g_ok_init = &g_a[3] - &g_a[1];  /* line 7: ok */
static int *get_ptr(void) { return &g_a[0]; }
static void take_pp(const int **pp) { (void)pp; }

void probe(const int *pa, const int *pb, int **pp, int **qq, struct box *sb, struct box *sc, int cond) {
    int a[4] = {1, 2, 3, 4};
    int b[4] = {5, 6, 7, 8};
    int m[2][4] = {{1, 2, 3, 4}, {5, 6, 7, 8}};
    struct box s = {{1, 2, 3, 4}, 1, 2, &a[0]};
    const int *p = &a[0];
    const int *q = a;
    const int *end = a + 4;
    const int *r;

    /* Valid same-object operations and exclusions (must NOT be flagged). */
    (void)(&a[3] - &a[1]);
    (void)((a + 3) - a);
    (void)(q - p);
    (void)(p < end);
    (void)(end > p);
    (void)(p <= q);
    (void)(q >= p);
    (void)((pa + 2) - pa);
    r = pa + 2;
    (void)(r - pa);
    (void)(pa < r);
    while (p < end) { ++p; }
    (void)(&s.arr[3] - &s.arr[1]);
    (void)(&sb->arr[3] - &sb->arr[1]);
    (void)(&m[0][3] - &m[0][1]);
    (void)((const unsigned char *)&s < (const unsigned char *)&s.x);
    (void)(&s.x < &s.y);
    (void)(pa == pb);
    (void)(pa != pb);
    (void)(&a[0] == &b[0]);
    (void)(&a[0] != &b[0]);
    (void)(pa == NULL);
    (void)(pa != NULL);
    (void)(NULL != pa);
    (void)(pa <= (const int *)0);
    (void)((const int *)0 < pa);
    (void)(pa - 1);
    (void)sys_cmp(pa, pb);
    (void)g_ok_init;
    (void)g_bad_init;

    /* Invalid Rule 18.2 subtractions. */
    (void)(&b[1] - &a[1]);         /* line 54: R18-2 distinct objects */
    (void)(pa - pb);               /* line 55: R18-2 unknown params */
    (void)(get_ptr() - a);         /* line 56: R18-2 call result */
    (void)(get_ptr() - get_ptr()); /* line 57: R18-2 call results */
    (void)(*pp - *qq);             /* line 58: R18-2 pointer load */
    (void)(*pp - *pp);             /* line 59: R18-2 pointer load */
    (void)(sb->p - sc->p);         /* line 60: R18-2 arrow ptr load */
    (void)(&m[1][0] - &m[0][0]);   /* line 61: R18-2 distinct sub-arrays */
    (void)(&s.y - &s.x);           /* line 62: R18-2 distinct members */
    (void)((const unsigned char *)&s.x - (const unsigned char *)&s); /* line 63: R18-2 struct vs member sub */

    /* Invalid Rule 18.3 relational comparisons. */
    (void)(pa < pb);                   /* line 66: R18-3 unknown params */
    (void)(pa > pb);                   /* line 67: R18-3 unknown params */
    (void)(pa <= pb);                  /* line 68: R18-3 unknown params */
    (void)(pa >= pb);                  /* line 69: R18-3 unknown params */
    (void)(&a[0] < &b[0]);             /* line 70: R18-3 distinct objects */
    (void)(get_ptr() < p);             /* line 71: R18-3 call result */
    (void)(*pp < *qq);                 /* line 72: R18-3 pointer load */
    (void)(&sb->arr[0] < &sc->arr[0]); /* line 73: R18-3 distinct struct params */
    (void)(&m[1][0] < &m[0][0]);       /* line 74: R18-3 distinct sub-arrays */

    /* Reassignment, branch merge, and escaped local pointer invalidation. */
    p = a;
    q = p + 2;
    p = b;
    (void)(q - p);               /* line 80: R18-2 reassigned to b */
    p = a;
    if (cond) { p = b; }
    (void)(p < end);             /* line 83: R18-3 branch merge */
    {
        const int *esc = a;
        take_pp(&esc);
        (void)(esc < end);       /* line 87: R18-3 escaped local ptr */
    }
    {
        int *c1 = get_ptr();
        int *c2 = get_ptr();
        (void)(c1 < c2);         /* line 92: R18-3 two call locals */
        (void)((c1 + 2) - c1);   /* line 93: ok same local ptr + offset */
    }
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	sysH := "static int sys_cmp(const int *a, const int *b) { return (a < b) ? (int)(b - a) : 0; }\n"
	if err := os.WriteFile(filepath.Join(dir, "sys/t_sys_probe.h"), []byte(sysH), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=freestanding", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0", "/workspace/src/probe.c",
		"--", "-std=c99", "-ffreestanding", "-isystem", "/workspace/src/sys")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint: %v, parse: %v, stderr: %s, stdout: %s", runErr, err, stderr, out)
	}
	want := map[int]string{
		6:  "T-M25-R18-2",
		54: "T-M25-R18-2",
		55: "T-M25-R18-2",
		56: "T-M25-R18-2",
		57: "T-M25-R18-2",
		58: "T-M25-R18-2",
		59: "T-M25-R18-2",
		60: "T-M25-R18-2",
		61: "T-M25-R18-2",
		62: "T-M25-R18-2",
		63: "T-M25-R18-2",
		66: "T-M25-R18-3",
		67: "T-M25-R18-3",
		68: "T-M25-R18-3",
		69: "T-M25-R18-3",
		70: "T-M25-R18-3",
		71: "T-M25-R18-3",
		72: "T-M25-R18-3",
		73: "T-M25-R18-3",
		74: "T-M25-R18-3",
		80: "T-M25-R18-2",
		83: "T-M25-R18-3",
		87: "T-M25-R18-3",
		92: "T-M25-R18-3",
	}
	seen := map[int]string{}
	for _, d := range ds {
		if d.RuleID != "T-M25-R18-2" && d.RuleID != "T-M25-R18-3" {
			continue
		}
		if filepath.Base(d.File) != "probe.c" {
			t.Errorf("unexpected non-probe finding: %+v", d)
			continue
		}
		if wantRule, ok := want[d.Line]; !ok || wantRule != d.RuleID || seen[d.Line] != "" {
			t.Errorf("unexpected finding at probe.c:%d: %+v", d.Line, d)
		}
		seen[d.Line] = d.RuleID
	}
	for line, rule := range want {
		if seen[line] != rule {
			t.Errorf("missing %s at probe.c:%d (output %s)", rule, line, out)
		}
	}
}

// Run the lint directly over a broad Rule 18.6 matrix covering all escape routes
// (return, out-parameter, struct parameter, file-scope/static pointer, outer-block
// local, local struct value copy, block-scope compound literal, parameter address,
// branch merges) and exclusions (static locals, caller buffers, callee arguments,
// same-block locals, NULL/reassigned pointers, unevaluated exprs, system headers).
func checkR186EscapeRoutes(t *testing.T, image string) {
	dir := t.TempDir()
	src := `#include <stddef.h>
#include <t_sys_r186.h>
struct holder { const int *p; int arr[4]; };
static const int *g_ptr = NULL;
static struct holder g_box = { NULL, {0, 0, 0, 0} };
static const int **g_pp = &g_ptr;
static void consume_local(const int *p) { (void)p; }
static void take_pp(const int **pp) { (void)pp; }

/* Negative cases: each marked line must emit T-M25-R18-6. */
static const int *bad_ret_addr(void) {
    int x = 1;
    return &x; /* line 13 */
}
static const int *bad_ret_array(void) {
    int buf[4] = {1, 2, 3, 4};
    return buf; /* line 17 */
}
static const int *bad_ret_tracked(void) {
    int buf[4] = {1, 2, 3, 4};
    const int *p = buf;
    p += 1;
    return p; /* line 23 */
}
static const int *bad_ret_param_addr(int val) {
    return &val; /* line 26 */
}
static const int *bad_ret_member(void) {
    struct holder h = { NULL, {1, 2, 3, 4} };
    return &h.arr[2]; /* line 30 */
}
static const int *bad_ret_ternary(const int *caller, int cond) {
    int x = 7;
    return cond ? &x : caller; /* line 34 */
}
static const int *bad_ret_after_exit(const int *caller, int cond) {
    int a = 1;
    const int *p = &a;
    if (cond) { return caller; }
    return p; /* line 40 */
}
static const int *bad_ret_both_branches(int cond) {
    int a = 1;
    int b = 2;
    const int *p;
    if (cond) { p = &a; } else { p = &b; }
    return p; /* line 47 */
}
static const int *bad_ret_compound_lit(void) {
    return (int[]){1, 2}; /* line 50 */
}
static struct holder bad_ret_struct(void) {
    int x = 3;
    struct holder h = { &x, {0, 0, 0, 0} };
    return h; /* line 55 */
}
static void bad_stores(const int **out, struct holder *out_s, const int *out_arr[], int cond) {
    int x = 1;
    int buf[4] = {1, 2, 3, 4};
    const int **alias = out;
    static const int *s_ptr = NULL;
    const int *outer_ptr = NULL;
    struct holder tmp;
    *out = &x;        /* line 64 */
    out_s->p = buf;   /* line 65 */
    *alias = &x;      /* line 66 */
    out_arr[0] = &x;  /* line 67 */
    g_ptr = &x;       /* line 68 */
    s_ptr = buf;      /* line 69 */
    g_box.p = &x;     /* line 70 */
    *g_pp = &x;       /* line 71 */
    if (cond) {
        int inner = 9;
        outer_ptr = &inner; /* line 74 */
    }
    tmp.p = &x;
    *out_s = tmp;     /* line 77 */
    (void)s_ptr;
    (void)outer_ptr;
}

/* Positive cases: must NOT emit T-M25-R18-6. */
static const int *ok_static_local(void) {
    static const int s = 1;
    return &s;
}
static const int *ok_static_array(void) {
    static const int sarr[4] = {1, 2, 3, 4};
    return sarr;
}
static const char *ok_string_lit(void) {
    return "hello";
}
const int *ok_caller(const int *caller, const int **out, struct holder *out_s, const struct holder *in_s, int *mut_caller, int cond) {
    int x = 1;
    int buf[4] = {1, 2, 3, 4};
    const int *p = &x;
    const int *q = p;
    consume_local(p);
    consume_local(buf);
    {
        const int *inner_p = &x;
        (void)inner_p;
    }
    *out = &caller[1];
    out_s->p = &in_s->arr[0];
    *mut_caller = x;
    (void)sizeof(&x);
    (void)sys_r186_escape();
    caller = &x;
    (void)*caller;
    p = NULL;
    *out = p;
    {
        const int *m = &x;
        if (cond) { m = &in_s->arr[0]; }
        *out = m;
    }
    {
        const int *esc = &x;
        take_pp(&esc);
        *out = esc;
    }
    (void)q;
    (void)bad_ret_addr;
    (void)bad_ret_array;
    (void)bad_ret_tracked;
    (void)bad_ret_param_addr;
    (void)bad_ret_member;
    (void)bad_ret_ternary;
    (void)bad_ret_after_exit;
    (void)bad_ret_both_branches;
    (void)bad_ret_compound_lit;
    (void)bad_ret_struct;
    (void)bad_stores;
    (void)ok_static_local;
    (void)ok_static_array;
    (void)ok_string_lit;
    return &in_s->arr[1];
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	sysH := "static const int *sys_r186_escape(void) { int v = 1; return &v; }\n"
	if err := os.WriteFile(filepath.Join(dir, "sys/t_sys_r186.h"), []byte(sysH), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=freestanding", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0", "/workspace/src/probe.c",
		"--", "-std=c99", "-ffreestanding", "-isystem", "/workspace/src/sys")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint: %v, parse: %v, stderr: %s, stdout: %s", runErr, err, stderr, out)
	}
	wantLines := map[int]bool{
		13: true,
		17: true,
		23: true,
		26: true,
		30: true,
		34: true,
		40: true,
		47: true,
		50: true,
		55: true,
		64: true,
		65: true,
		66: true,
		67: true,
		68: true,
		69: true,
		70: true,
		71: true,
		74: true,
		77: true,
	}
	seen := map[int]int{}
	for _, d := range ds {
		if d.RuleID != "T-M25-R18-6" {
			continue
		}
		if filepath.Base(d.File) != "probe.c" {
			t.Errorf("unexpected non-probe finding: %+v", d)
			continue
		}
		if !wantLines[d.Line] || seen[d.Line] > 0 {
			t.Errorf("unexpected T-M25-R18-6 at probe.c:%d: %+v", d.Line, d)
		}
		seen[d.Line]++
	}
	for line := range wantLines {
		if seen[line] != 1 {
			t.Errorf("missing T-M25-R18-6 at probe.c:%d (output %s)", line, out)
		}
	}
}

// checkD415FloatBoundaries (CP 8.10) runs tartarus-lint directly over a Dir 4.15
// boundary matrix covering bare float/double division, guard shapes (if, while,
// assert, t_assert, bool condition var, early-exit, guarded/unguarded ternary,
// straight-line alias, struct member, reassignment invalidation, wrong guards),
// t_f64_div, math domain calls (sqrt/log/acos/pow/fmod/atan2), float-to-integer
// conversions (explicit, implicit, half-guarded, both bounds, fabsf, constants),
// and exclusions (unevaluated sizeof, float ==/!= owned by T-L1-FLOAT-EQ, and
// -isystem headers).
func checkD415FloatBoundaries(t *testing.T, image string) {
	dir := t.TempDir()
	src := `#include <assert.h>
#include <stddef.h>
#include "tartarus.h"
#include <t_sys_d415.h>

extern double sqrt(double);
extern double log(double);
extern double acos(double);
extern double pow(double, double);
extern double fmod(double, double);
extern double atan2(double, double);
extern float fabsf(float);
extern double t_f64_div(double, double);
struct fbox { float v; };

/* bare division: unguarded float/double, guarded, const-nonzero, const-zero */
static float d_bare_unguarded(float a, float b) {
    return a / b; /*@d4-15*/
}
static double d_bare_unguarded_d(double a, double b) {
    return a / b; /*@d4-15*/
}
static float d_bare_guarded(float a, float b) {
    float q = 0.0f;
    if (b > 0.0f) { q = a / b; }
    return q;
}
static float d_bare_const_nonzero(float a) {
    return a / 2.0f;
}
static float d_bare_const_zero(float a) {
    return a / 0.0f; /*@d4-15*/
}

/* guard shapes */
static float d_guard_ge_wrong(float a, float b) {
    float q = 0.0f;
    if (b >= 0.0f) { q = a / b; } /*@d4-15*/
    return q;
}
static float d_guard_eq_wrong_branch(float a, float b) {
    float q = 0.0f;
    if (b == 0.0f) { q = a / b; } /*@d4-15*/
    return q;
}
static float d_guard_early_exit(float a, float b) {
    if (b <= 0.0f) { return 0.0f; }
    return a / b;
}
static float d_guard_assert(float a, float b) {
    assert(b > 0.0f);
    return a / b;
}
static float d_guard_tassert(float a, float b) {
    t_assert(b > 0.0f);
    return a / b;
}
static float d_guard_bool_var(float a, float b) {
    t_bool ok = (b > 0.0f);
    t_assert(ok);
    return a / b;
}
static float d_guard_ternary_bad(float a, float b, int c) {
    return c ? (a / b) : 0.0f; /*@d4-15*/
}
static float d_guard_ternary_ok(float a, float b) {
    return (b > 0.0f) ? (a / b) : 0.0f;
}
static float d_guard_while(float a, float b) {
    float q = 0.0f;
    while (b > 1.0f) {
        q = a / b;
        b = b / 2.0f;
    }
    return q;
}

/* reassignment, straight-line alias, pointer indirection, struct member */
static float d_guard_reassigned(float a, float b) {
    float q = 0.0f;
    if (b > 0.0f) {
        b = a;
        q = a / b; /*@d4-15*/
    }
    return q;
}
static float d_guard_alias_ok(float a, float b) {
    if (b > 0.0f) {
        float d = b;
        return a / d;
    }
    return 0.0f;
}
static float d_div_ptr_deref(float a, float b) {
    float *pb = &b;
    return a / *pb; /*@d4-15*/
}
static float d_div_member(struct fbox box, float a) {
    return a / box.v; /*@d4-15*/
}
static float d_div_member_guarded(struct fbox box, float a) {
    float q = 0.0f;
    if (box.v > 0.0f) { q = a / box.v; }
    return q;
}

/* t_f64_div: unguarded vs guarded */
static double d_f64div_unguarded(double a, double b) {
    return t_f64_div(a, b); /*@d4-15*/
}
static double d_f64div_guarded(double a, double b) {
    if (b > 0.0) { return t_f64_div(a, b); }
    return 0.0;
}

/* domain calls: unguarded vs guarded vs constant argument */
static double d_sqrt_unguarded(double x) {
    return sqrt(x); /*@d4-15*/
}
static double d_sqrt_inverted(double x) {
    if (x < 0.0) { return sqrt(x); } /*@d4-15*/
    return 0.0;
}
static double d_acos_half_guarded(double x) {
    if (x <= 1.0) { return acos(x); } /*@d4-15*/
    return 0.0;
}
static double d_conditional_write(double a, double b, int flag) {
    if (b > 0.0) {
        (void)(flag ? (b = 0.0) : b);
        return a / b; /*@d4-15*/
    }
    return 0.0;
}
static double d_else_write(double a, double b) {
    if (b <= 0.0) { return 0.0; } else { b = 0.0; }
    return a / b; /*@d4-15*/
}
static double d_sqrt_guarded(double x) {
    double r = 0.0;
    if (x >= 0.0) { r = sqrt(x); }
    return r;
}
static double d_sqrt_early_exit(double x) {
    if (x < 0.0) { return 0.0; }
    return sqrt(x);
}
static double d_sqrt_const(void) {
    return sqrt(4.0);
}
static double d_log_unguarded(double x) {
    return log(x); /*@d4-15*/
}
static double d_log_guarded(double x) {
    double r = 0.0;
    if (x > 0.0) { r = log(x); }
    return r;
}
static double d_acos_unguarded(double x) {
    return acos(x); /*@d4-15*/
}
static double d_acos_guarded(double x) {
    double r = 0.0;
    if ((x >= -1.0) && (x <= 1.0)) { r = acos(x); }
    return r;
}
static double d_pow_unguarded(double x, double y) {
    return pow(x, y); /*@d4-15*/
}
static double d_pow_guarded(double x) {
    if (x > 0.0) { return pow(x, 2.0); }
    return 0.0;
}
static double d_fmod_unguarded(double x, double y) {
    return fmod(x, y); /*@d4-15*/
}
static double d_atan2_unguarded(double y, double x) {
    return atan2(y, x); /*@d4-15*/
}
static double d_atan2_guarded(double y, double x) {
    if (x > 0.0) { return atan2(y, x); }
    return 0.0;
}

/* float -> integer */
static t_i32 d_f2i_explicit(double x) {
    return (t_i32)x; /*@d4-15*/
}
static t_i32 d_f2i_implicit(double x) {
    t_i32 n;
    n = x; /*@d4-15*/
    return n;
}
static t_i32 d_f2i_half_guarded(double x) {
    t_i32 n = 0;
    if (x >= 0.0) { n = (t_i32)x; } /*@d4-15*/
    return n;
}
static t_i32 d_f2i_both_bounds(double x) {
    t_i32 n = 0;
    if ((x >= -1000.0) && (x <= 1000.0)) { n = (t_i32)x; }
    return n;
}
static t_i32 d_f2i_seq_early_exit(double x) {
    if (x < -1000.0) { return -1000; }
    if (x > 1000.0) { return 1000; }
    return (t_i32)x;
}
static t_i32 d_f2i_fabs_bound(float x) {
    t_i32 n = 0;
    if (fabsf(x) <= 1000.0f) { n = (t_i32)x; }
    return n;
}
static t_i32 d_f2i_const_in_range(void) {
    return (t_i32)2.5;
}
static t_i32 d_f2i_const_out_of_range(void) {
    return (t_i32)1.0e12; /*@d4-15*/
}

/* exclusions: unevaluated sizeof, float == / != (T-L1-FLOAT-EQ owns them) */
static size_t d_sizeof_expr(double a, double b) {
    return sizeof(a / b);
}
static int d_float_eq(double a, double b) {
    return (a == b) ? 1 : 0;
}
static int d_float_ne(double a, double b) {
    return (a != b) ? 1 : 0;
}

static void d_touch(void) {
    (void)d_bare_unguarded; (void)d_bare_unguarded_d; (void)d_bare_guarded;
    (void)d_bare_const_nonzero; (void)d_bare_const_zero; (void)d_guard_ge_wrong;
    (void)d_guard_eq_wrong_branch; (void)d_guard_early_exit; (void)d_guard_assert;
    (void)d_guard_tassert; (void)d_guard_bool_var; (void)d_guard_ternary_bad;
    (void)d_guard_ternary_ok; (void)d_guard_while; (void)d_guard_reassigned;
    (void)d_guard_alias_ok; (void)d_div_ptr_deref; (void)d_div_member;
    (void)d_div_member_guarded; (void)d_f64div_unguarded; (void)d_f64div_guarded;
    (void)d_sqrt_inverted; (void)d_acos_half_guarded;
    (void)d_conditional_write; (void)d_else_write;
    (void)d_sqrt_unguarded; (void)d_sqrt_guarded; (void)d_sqrt_early_exit;
    (void)d_sqrt_const; (void)d_log_unguarded; (void)d_log_guarded;
    (void)d_acos_unguarded; (void)d_acos_guarded; (void)d_pow_unguarded;
    (void)d_pow_guarded; (void)d_fmod_unguarded; (void)d_atan2_unguarded;
    (void)d_atan2_guarded; (void)d_f2i_explicit; (void)d_f2i_implicit;
    (void)d_f2i_half_guarded; (void)d_f2i_both_bounds; (void)d_f2i_seq_early_exit;
    (void)d_f2i_fabs_bound; (void)d_f2i_const_in_range; (void)d_f2i_const_out_of_range;
    (void)d_sizeof_expr; (void)d_float_eq; (void)d_float_ne;
    (void)d_touch; (void)sys_d415_div;
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tartarus.h"), []byte(
		"#ifndef TARTARUS_H\n#define TARTARUS_H\n"+
			"typedef unsigned int t_u32;\ntypedef int t_i32;\ntypedef int t_bool;\n"+
			"void t_assert(t_bool ok);\n#endif\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	sysH := "static float sys_d415_div(float a, float b) { return a / b; }\n"
	if err := os.WriteFile(filepath.Join(dir, "sys", "t_sys_d415.h"), []byte(sysH), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0", "/workspace/src/probe.c",
		"--", "-std=c99", "-isystem", "/workspace/src/sys")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint: %v, parse: %v, stderr: %s, stdout: %s", runErr, err, stderr, out)
	}
	want := map[int]bool{}
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "/*@d4-15*/") {
			want[i+1] = true
		}
	}
	if len(want) == 0 {
		t.Fatal("probe has no /*@d4-15*/ markers")
	}
	seen := map[int]int{}
	for _, d := range ds {
		if d.RuleID != "T-M25-D4-15" {
			continue
		}
		if filepath.Base(d.File) != "probe.c" {
			t.Errorf("unexpected non-probe D4-15 finding: %+v", d)
			continue
		}
		if !want[d.Line] || seen[d.Line] > 0 {
			t.Errorf("unexpected T-M25-D4-15 at probe.c:%d: %s", d.Line, d.Message)
		}
		seen[d.Line]++
	}
	for line := range want {
		if seen[line] != 1 {
			t.Errorf("missing T-M25-D4-15 at probe.c:%d (output %s)", line, out)
		}
	}
}

// This extends the existing fixture runner with a direct sandbox lint probe.
// A transcript cannot compare the exact set of marked source lines.
func checkBoundaryFlow(t *testing.T, image string) {
	dir := t.TempDir()
	src := `#include "t_os.h"
extern unsigned t_os_unrelated(void);
extern void clean(unsigned, unsigned *);
extern void *memset(void *, int, __SIZE_TYPE__);
struct rec { unsigned len; unsigned cap; };
unsigned probe(unsigned flag, unsigned *a) {
    unsigned n, x, i;
    unsigned b[2];
    struct rec s;
    x = 0U;
    if (flag) { x = t_os_count(); }
    a[x] = 0; /*@flow*/
    if (x >= 4U) { a[x] = 0; } /*@flow*/
    t_os_read(&n);
    x = n + 1U;
    if (flag) { if (x < 4U) { a[x] = 0; } }
    a[x] = 1; /*@flow*/
    if (x >= 4U) return 0;
    a[x] = 2;
    x = t_os_count();
    a[x] = 3; /*@flow*/
    a[0] = 1U << n; /*@flow*/
    a[1] = 12U / n; /*@flow*/
    memset(a, 0, n); /*@flow*/
    for (i = 0; i < n; ++i) { a[i] = i; } /*@flow*/
    x = t_os_count();
    if (flag || x >= 4U) return 0;
    a[x] = 4;
    x = t_os_count();
    if (x < 4U || flag) { a[x] = 5; } /*@flow*/
    if (flag && x < 4U) { a[x] = 6; }
    if (x >= 4U && flag) { a[x] = 7; } /*@flow*/
    if (!(x >= 4U)) { a[x] = 8; }
    if (!(x < 4U)) { a[x] = 9; } /*@flow*/
    a[(x >= 4U) ? 1U : 0U] = 10;
    a[x & 3U] = 11;
    a[x % 4U] = 12;
    a[x & n] = 13; /*@flow*/
    t_os_read(&s.len);
    if (s.len < 4U) { a[s.len] = 14; } /*@flow*/
    a[s.len] = 15; /*@flow*/
    if (s.cap < 4U) { a[s.len] = 18; } /*@flow*/
    switch (x < 4U) { case 1: a[x] = 16; break; default: break; } /*@flow*/
    t_os_read(&n);
    b[0] = n;
    a[b[0]] = 17; /*@flow*/
    t_os_read(&n);
    clean(n, &x);
    a[x] = n;
    a[n] = 1;
    return a[t_os_unrelated()];
}
`
	for name, body := range map[string]string{"probe.c": src, "t_os.h": "unsigned t_os_count(void); void t_os_read(unsigned *);\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0", "--taint-header=/workspace/src/t_os.h", "--taint-sanitizer=clean", "/workspace/src/probe.c", "--", "-std=c89")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	want := map[int]bool{}
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "/*@flow*/") {
			want[i+1] = true
		}
	}
	for _, d := range ds {
		if d.RuleID != "T-M25-D4-14" {
			continue
		}
		if !want[d.Line] {
			t.Errorf("unexpected taint: %+v", d)
		}
		delete(want, d.Line)
	}
	if len(want) > 0 {
		t.Fatalf("missing taint on %v: %s", want, out)
	}
}

// Probe the complete spelling table and both sides of the scope boundary.
func checkIdentifierScopes(t *testing.T, image string) {
	dir := t.TempDir()
	files := map[string]string{
		"first.c": `extern int modern;
extern int modern;
int codeO;
#define code0 3
#define limitS 5
int limit5;
enum { sizeZ = 2 };
int size2;
struct pair { int itemB; int item8; };
struct other { int itemb; };
void f(int wiI) {
    int wil;
    { int part; }
    { int PART; }
}
void g(void) { int wi1; }
int vvord;
int word;
enum { supplyO };
enum { supply0 };
int ratio;
typedef int (*ratio_fn)(int RATIO, int extra);
typedef int (*count_fn)(int countO, int count0);
struct ops { int (*step)(int ratIo); int (*span)(int width, int WIDTH); };
typedef int (*len_a)(int len);
typedef int (*len_b)(int LEN);
int h(int (*cb)(int Ratio, int Size), int size) { int (*local)(int RATIO) = 0; return (local == 0 && cb == 0) ? size : 0; }
int k(int (*cb)(int mark, int MARK));
typedef int sum_fn(int total, int tota1);
`,
		"second.c": "int modem;\nextern int modem;\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"/workspace/src/first.c", "/workspace/src/second.c", "--", "-std=c89")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	// Lines 21-29: a prototype that declares no function is its own scope
	// (CP 8.12), so only 23, 24, 28 and 29 collide, each within one prototype.
	want := map[int]int{4: 3, 6: 5, 8: 7, 9: 9, 12: 11, 18: 17, 20: 19, 1: 1, 23: 23, 24: 24, 28: 28, 29: 29}
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatal(d)
		}
		if d.RuleID != "T-M25-D4-5" {
			continue
		}
		file := "first.c"
		if d.Line == 1 {
			file = "second.c"
		}
		if d.File != file || len(d.Related) != 1 || d.Related[0].File != "first.c" || want[d.Line] == 0 || want[d.Line] != d.Related[0].Line {
			t.Errorf("unexpected collision: %+v", d)
		}
		delete(want, d.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing collisions %v: %s %s", want, out, stderr)
	}
}

// checkD46Finding pins the Dir 4.6 message, hint and suggested fix of each
// negative fixture (CP 8.13): only unsigned char and a 32-bit int get a
// replacement, and it is never applied by check.
func checkD46Finding(t *testing.T, dirName string, d *diag.Diagnostic) {
	t.Helper()
	want := map[string][3]string{
		"neg_int_param":      {"parameter 'value'", "'int'", "t_i32"},
		"neg_long_field":     {"field 'weight'", "'long'", ""},
		"neg_unsigned_local": {"object 'low'", "'unsigned char'", "t_u8"},
	}[dirName]
	if d.Severity != "error" || !strings.Contains(d.Message, want[0]) || !strings.Contains(d.Message, want[1]) ||
		!strings.Contains(d.Hint, "t_u8, t_i8, t_u16, t_i16, t_u32, t_i32") || !strings.Contains(d.Hint, "t_u64 API") {
		t.Fatalf("Dir 4.6 %s: incomplete finding %+v", dirName, d)
	}
	if want[2] == "" {
		if len(d.Fixes) != 0 || !strings.Contains(d.Message, "64 bits") {
			t.Fatalf("Dir 4.6 %s: a 64-bit long has no sized typedef and no fix: %+v", dirName, d)
		}
		return
	}
	if !strings.Contains(d.Message, "use "+want[2]) || len(d.Fixes) != 1 {
		t.Fatalf("Dir 4.6 %s: want one suggested %s fix: %+v", dirName, want[2], d)
	}
	f := d.Fixes[0]
	if f.Applicability != "suggested" || f.ID != "T-M25-D4-6-typedef" || f.Replacement != want[2] || f.Range.StartLine != d.Line {
		t.Fatalf("Dir 4.6 %s: fix %+v, want suggested %s", dirName, f, want[2])
	}
}

// checkSizedTypedefs probes every declaration form of Dir 4.6 (CP 8.13) in
// one translation unit: which written types are reported, which declarations
// are exempt (main and argc, plain char text, typedef names, _Bool, floating
// types, _BitInt, typeof), and that the typedef definitions in
// tartarus_types.h, outside the slice, are never reported.
func checkSizedTypedefs(t *testing.T, image string) {
	dir := t.TempDir()
	body := `#include "tartarus.h"
typedef unsigned long probe_word;
typedef t_u32 probe_count;
struct probe_flags { unsigned int ready : 1; t_u8 kind; };
signed char probe_delta;
short probe_short;
unsigned probe_bare;
long long probe_wide;
int probe_a, probe_b;
typedef void (*probe_cb)(long, t_u32 width);
static t_u32 probe_call(unsigned short (*fn)(t_u8 tag), probe_cb done);
static t_u32 probe_call(unsigned short (*fn)(t_u8 tag), probe_cb done) { (void)fn; (void)done; return 0U; }
const unsigned char *probe_bytes;
int *probe_ptrs[2];
static long probe_result(void) { return 0L; }
const char *probe_text = "plain char";
char probe_letter = 'x';
_Bool probe_flag;
float probe_ratio;
double probe_scale;
_BitInt(33) probe_bits;
__typeof__(probe_short) probe_copy;
probe_word probe_alias;
__typeof__(unsigned short) probe_typeof;
int main(int argc, char **argv) { (void)argc; (void)argv; return (int)probe_result(); }
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"/workspace/src/probe.c", "--", "-std=c17", "-I/opt/tartarus/include")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	// Line -> the declaration each report must name.
	want := map[int]string{
		2: "typedef 'probe_word'", 4: "field 'ready'", 5: "object 'probe_delta'",
		6: "object 'probe_short'", 7: "object 'probe_bare'", 8: "object 'probe_wide'",
		9: "object 'probe_a'", 10: "an unnamed parameter", 11: "parameter 'fn'",
		12: "parameter 'fn'", 13: "object 'probe_bytes'", 24: "object 'probe_typeof'", 14: "object 'probe_ptrs'", 15: "the return type of 'probe_result'",
	}
	got := map[int]int{}
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatal(d)
		}
		if d.RuleID != "T-M25-D4-6" {
			continue
		}
		got[d.Line]++
		if d.File != "probe.c" || want[d.Line] == "" || !strings.Contains(d.Message, want[d.Line]) {
			t.Errorf("unexpected Dir 4.6 report: %+v", d)
		}
	}
	for line := range want {
		if got[line] != 1 {
			t.Errorf("line %d (%s): %d reports, want 1", line, want[line], got[line])
		}
	}
	if t.Failed() {
		t.Fatalf("lint output: %s %s", out, stderr)
	}
	checkSizedTypesHeaderSkip(t, image)
}

// checkEssentialTypes (CP 8.22) runs the lint on one translation unit that
// exercises the essential-type helper through Rules 10.2, 10.5 and 14.1. A
// line ending in "want <rule>" must hold exactly one report of that rule;
// every other line must hold none of the three.
func checkEssentialTypes(t *testing.T, image string) {
	dir := t.TempDir()
	body := `#include "tartarus.h"
enum probe_color { P_RED = 1, P_GREEN = 2 };
typedef enum { A_ONE = 1, A_TWO = 2 } probe_anon_t;
enum { U_ONE = 1, U_TWO = 2 };
struct probe_stat { t_u8 count; t_bool ready; float ratio; };
struct probe_rec { struct probe_stat stat; int key; };
static void probe_touch(float *p) { *p = *p + 0.0f; }
static t_bool probe_ok(int v) { return (v > 0); }
int main(void) {
    char c = 'a';
    char d = 'b';
    char *p = &c;
    char *q = &d;
    int n = 3;
    int i;
    t_u8 u8 = 1U;
    t_u32 u32 = 2U;
    t_bool b = T_FALSE;
    float f = 0.0f;
    double dbl = 0.0;
    enum probe_color col = P_RED;
    enum probe_color col2 = P_GREEN;
    probe_anon_t anon = A_ONE;
    struct probe_stat st = { 0U, T_TRUE, 0.0f };
    struct probe_rec rec = { { 0U, T_FALSE, 0.0f }, 0 };
    char init = c + 4;
    /* Rule 10.2: the allowed forms. */
    c = c - '0';
    n = c - 'a';
    c = c - 'A';
    c = c + 1;
    c += 1;
    c = 1 + c;
    c = (char)(c + 2);
    c = (char)(3 + c);
    c = c + U_ONE;
    c -= '0';
    u8 = (t_u8)((t_u8)'0' + u8);
    n = init;
    /* Rule 10.2: reported. */
    c = c + d; /* want T-M25-R10-2 */
    c = n - c; /* want T-M25-R10-2 */
    c = c + n; /* want T-M25-R10-2 */
    c = c - 1; /* want T-M25-R10-2 */
    c = c - 'b'; /* want T-M25-R10-2 */
    c = c + b; /* want T-M25-R10-2 */
    c = c + T_TRUE; /* want T-M25-R10-2 */
    c = c + col; /* want T-M25-R10-2 */
    c = c + f; /* want T-M25-R10-2 */
    q = p + c; /* want T-M25-R10-2 */
    c += n; /* want T-M25-R10-2 */
    c -= 1; /* want T-M25-R10-2 */
    c = c + 'a'; /* want T-M25-R10-2 */
    c = c + u8; /* want T-M25-R10-2 */
    n = c + 1; /* want T-M25-R10-2 */
    c = (char)('0' + (int)u32); /* want T-M25-R10-2 */
    /* Rule 10.5: allowed casts. */
    b = (t_bool)(n == 3);
    b = (t_bool)T_TRUE;
    b = (t_bool)b;
    b = (t_bool)((n > 0) ? T_TRUE : T_FALSE);
    b = (t_bool)probe_ok(n);
    b = (t_bool)st.ready;
    u8 = (t_u8)c;
    c = (char)u8;
    u32 = (t_u32)(t_u8)c;
    u32 = (t_u32)col;
    f = (float)n;
    dbl = (double)f;
    col = (enum probe_color)P_RED;
    col = (enum probe_color)col2;
    anon = (probe_anon_t)A_TWO;
    (void)n;
    q = (char *)&n;
    p = (char *)p;
    /* Rule 10.5: reported. */
    b = (t_bool)n; /* want T-M25-R10-5 */
    n = (int)b; /* want T-M25-R10-5 */
    u32 = (t_u32)T_FALSE; /* want T-M25-R10-5 */
    u32 = (t_u32)st.ready; /* want T-M25-R10-5 */
    u32 = (t_u32)probe_ok(n); /* want T-M25-R10-5 */
    col = (enum probe_color)n; /* want T-M25-R10-5 */
    col = (enum probe_color)U_ONE; /* want T-M25-R10-5 */
    col = (enum probe_color)anon; /* want T-M25-R10-5 */
    f = (float)c; /* want T-M25-R10-5 */
    c = (char)f; /* want T-M25-R10-5 */
    c = (char)0.5; /* want T-M25-R10-5 */
    n = (int)(n < 5); /* want T-M25-R10-5 */
    b = (t_bool)(u32 & 1U); /* want T-M25-R10-5 */
    /* Rule 14.1: not loop counters. */
    for (i = 0; i < 4; i++) {
        f += 1.0f;
    }
    while (rec.stat.ratio > 0.0f) {
        n++;
        if (n > 5) { break; }
    }
    do {
        n--;
    } while ((f > 0.0f) && (n > 0));
    while (n > 0) {
        for (i = 0; i < 2; i++) {
            if (f > 5.0f) { break; }
        }
        f = 0.0f;
        n--;
    }
    while (n > 0) {
        switch (n) {
        case 1:
            if (f > 1.0f) { break; }
            break;
        default:
            break;
        }
        f += 0.1f;
        n--;
    }
    while (n < 10) {
        if (st.ratio > 0.0f) { return 0; }
        st.ratio = 1.0f;
        n++;
    }
    while (f < 9.0f) {
        n = n + (int)sizeof(f += 1.0f);
    }
    /* Rule 14.1: reported. */
    while (f < 1.0f) { /* want T-M25-R14-1 */
        f += 0.1f;
    }
    for (f = 0.0f; f < 1.0f; f += 0.1f) { /* want T-M25-R14-1 */
        n++;
    }
    do {
        f -= 1.0f;
    } while (f > 0.0f); /* want T-M25-R14-1 */
    while (st.ratio < 2.0f) { /* want T-M25-R14-1 */
        st.ratio += 0.5f;
    }
    while (rec.stat.ratio < 2.0f) { /* want T-M25-R14-1 */
        rec.stat = st;
    }
    while (n > 0) {
        if (f > 1.0f) { break; } /* want T-M25-R14-1 */
        f = 0.0f;
        n--;
    }
    while (f < 1.0f) { /* want T-M25-R14-1 */
        probe_touch(&f);
        n++;
    }
    for (i = 0; i < 3; i++) {
        while (f < 1.0f) { /* want T-M25-R14-1 */
            f += 0.25f;
        }
    }
    while ((f += 1.0f) < 2.0f) { /* want T-M25-R14-1 */
        n++;
    }
    for (;;) {
        dbl = dbl + 0.5;
        if (dbl > 3.0) { /* want T-M25-R14-1 */
            break;
        }
    }
    return n + (int)u32 + (int)dbl + (int)c + (int)u8 + (int)anon + (int)q[0];
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	want := map[int]string{}
	for i, line := range strings.Split(body, "\n") {
		if at := strings.Index(line, "want T-M25-"); at >= 0 {
			want[i+1] = strings.TrimSuffix(strings.TrimSpace(line[at+len("want "):]), "*/")
			want[i+1] = strings.TrimSpace(want[i+1])
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"/workspace/src/probe.c", "--", "-std=c17", "-I/opt/tartarus/include")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	got := map[int]int{}
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatal(d)
		}
		if d.RuleID != "T-M25-R10-2" && d.RuleID != "T-M25-R10-5" && d.RuleID != "T-M25-R14-1" {
			continue
		}
		got[d.Line]++
		if d.File != "probe.c" || want[d.Line] != d.RuleID {
			t.Errorf("unexpected report: %+v", d)
		}
	}
	for line, rule := range want {
		if got[line] != 1 {
			t.Errorf("line %d (%s): %d reports, want 1", line, rule, got[line])
		}
	}
	if t.Failed() {
		t.Fatalf("lint output: %s %s", out, stderr)
	}
}

// checkConversionDecays (CP 8.23) runs the lint on one translation unit that
// exercises Rules 11.1, 11.2, 17.12 and 18.9 in C17, where every array
// decays. A line ending in "want <rule>" must hold exactly one report of
// that rule; every other line must hold none of the four.
func checkConversionDecays(t *testing.T, image string) {
	dir := t.TempDir()
	body := `#include "tartarus.h"
typedef void (*probe_fn)(t_u32 x);
typedef t_u32 (*probe_get)(void);
struct probe_opaque;
struct probe_full { t_u32 v; };
struct probe_late;
struct probe_ml_s;
struct probe_mk_s;
struct probe_mu_s;
struct probe_box { t_u8 bytes[4]; t_u32 n; };
static void probe_a(t_u32 x) { (void)x; }
static void probe_b(t_u32 x) { (void)x; }
static t_u32 probe_c(void) { return 1U; }
static struct probe_box probe_make(void) { struct probe_box b = { { 1U, 2U, 3U, 4U }, 4U }; return b; }
static t_u8 probe_first(const t_u8 *p) { return p[0]; }
static void probe_take(struct probe_opaque *h) { (void)h; }
static void probe_const(const struct probe_opaque *h) { (void)h; }
static void probe_sink(const void *a) { (void)a; }
static probe_fn probe_pick(t_u32 k) { return (k == 0U) ? &probe_a : &probe_b; }
static probe_fn probe_bare(void) { return probe_a; } /* want T-M25-R17-12 */
static void *probe_early(struct probe_late *l) { return l; } /* want T-M25-R11-2 */
struct probe_late { t_u32 w; };
static void *probe_after(struct probe_late *l) { return l; }
#define PROBE_BOTH ((void)probe_a, (void)probe_b)
#define PROBE_EARLY_LATE static void *probe_ml(struct probe_ml_s *m) { return m; } struct probe_ml_s { t_u32 z; };
PROBE_EARLY_LATE /* want T-M25-R11-2 */
#define PROBE_DEF_FIRST(DEF) DEF static void *probe_mk(struct probe_mk_s *m) { return m; }
PROBE_DEF_FIRST(struct probe_mk_s { t_u32 z; };)
#define PROBE_USE_FIRST(USE) USE struct probe_mu_s { t_u32 z; };
PROBE_USE_FIRST(static void *probe_mu(struct probe_mu_s *m) { return m; }) /* want T-M25-R11-2 */
int main(void) {
    probe_fn table[2] = { &probe_a, &probe_b };
    probe_fn bad_table[2] = { probe_a, &probe_b }; /* want T-M25-R17-12 */
    probe_fn p = &probe_a;
    probe_fn q = 0;
    probe_fn same = (probe_fn)&probe_a;
    probe_get g = &probe_c;
    void (*zero)(void) = (void (*)(void))0;
    void *v = (void *)&probe_a; /* want T-M25-R11-1 */
    unsigned long addr = (unsigned long)p; /* want T-M25-R11-1 */
    probe_fn r = (probe_fn)g; /* want T-M25-R11-1 */
    probe_fn s = (probe_fn)&probe_c; /* want T-M25-R11-1 */
    probe_fn t = (probe_fn)addr; /* want T-M25-R11-1 */
    _Bool truth = p; /* want T-M25-R11-1 */
    struct probe_opaque *h = 0;
    struct probe_full full = { 1U };
    struct probe_full *fp = &full;
    void *vf = fp;
    const struct probe_opaque *ch = h;
    void *vh = h; /* want T-M25-R11-2 */
    struct probe_opaque *h2 = (struct probe_opaque *)vf; /* want T-M25-R11-2 */
    struct probe_full *f2 = (struct probe_full *)h; /* want T-M25-R11-2 */
    unsigned long ha = (unsigned long)h; /* want T-M25-R11-2 */
    _Bool held = h; /* want T-M25-R11-2 */
    _Bool full_held = fp;
    struct probe_late late = { 0U };
    void *vl = &late;
    _Atomic(struct probe_opaque *) ah = 0;
    struct probe_opaque *h3 = ah;
    _Atomic(probe_fn) af = &probe_a;
    probe_fn p3 = af;
    struct probe_box box = probe_make();
    t_u8 x = probe_first(box.bytes);
    x = probe_make().bytes[1]; /* want T-M25-R18-9 */
    x = probe_first(probe_make().bytes); /* want T-M25-R18-9 */
    x = (box = probe_make()).bytes[0]; /* want T-M25-R18-9 */
    x = (t_u8)(sizeof probe_make().bytes);
    x = box.bytes[2];
    p(1U);
    (*p)(2U);
    probe_a(3U);
    (probe_a)(4U);
    (&probe_b)(5U);
    table[0](6U);
    (void)p;
    (void)probe_a; /* want T-M25-R17-12 */
    if (p == &probe_a) { x = 1U; }
    if (p == probe_b) { x = 2U; } /* want T-M25-R17-12 */
    p = probe_b; /* want T-M25-R17-12 */
    PROBE_BOTH; /* want T-M25-R17-12 x2 */
    probe_sink((probe_get)p); /* want T-M25-R11-1 x2 */
    if (p) { x = 3U; }
    if (!h) { x = 4U; }
    if (p && h) { x = 5U; }
    p = probe_pick(1U);
    probe_take(h);
    probe_const(h);
    (void)ch; (void)h2; (void)f2; (void)vf; (void)vl; (void)v; (void)q; (void)same;
    (void)zero; (void)r; (void)s; (void)t; (void)bad_table; (void)ha; (void)vh;
    (void)probe_bare(); (void)probe_early(&late); (void)probe_after(&late);
    (void)probe_ml(0); (void)probe_mk(0); (void)probe_mu(0); (void)h3; (void)p3;
    (void)truth; (void)held; (void)full_held;
    return (int)x + (int)fp->v + (int)g();
}
`
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rules := map[string]bool{"T-M25-R11-1": true, "T-M25-R11-2": true, "T-M25-R17-12": true, "T-M25-R18-9": true}
	want := map[int]string{}
	wantN := map[int]int{}
	for i, line := range strings.Split(body, "\n") {
		if at := strings.Index(line, "want T-M25-"); at >= 0 {
			// "want <rule>" is one report; "want <rule> x2" two (two
			// findings from one macro body or one token, CP 8.23 review).
			fields := strings.Fields(strings.TrimSuffix(strings.TrimSpace(line[at+len("want "):]), "*/"))
			want[i+1] = fields[0]
			wantN[i+1] = 1
			if len(fields) > 1 && fields[1] == "x2" {
				wantN[i+1] = 2
			}
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"/workspace/src/probe.c", "--", "-std=c17", "-I/opt/tartarus/include")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	got := map[int]int{}
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatal(d)
		}
		if !rules[d.RuleID] {
			continue
		}
		got[d.Line]++
		if d.File != "probe.c" || want[d.Line] != d.RuleID {
			t.Errorf("unexpected report: %+v", d)
		}
	}
	for line, rule := range want {
		if got[line] != wantN[line] {
			t.Errorf("line %d (%s): %d reports, want %d", line, rule, got[line], wantN[line])
		}
	}
	if t.Failed() {
		t.Fatalf("lint output: %s %s", out, stderr)
	}
}

// checkQualifiedFunctionTypes (CP 8.24) runs the lint on one translation unit
// that writes const and volatile beside a function type in every place a type
// can stand, in C89 and C17. A line ending in "want" holds one report of Rule
// 17.13 ("want x2" two), every other line none. Each report must carry one
// deletion whose range is exactly the qualifier and the blanks after it, or,
// on a line marked "nofix" (the word comes from a macro), a declined one. It
// is Go code, not a transcript, because it reads each range back from the
// source.
func checkQualifiedFunctionTypes(t *testing.T, image string) {
	dir := t.TempDir()
	files := map[string]string{
		"probe.h": `#ifndef PROBE_H
#define PROBE_H
typedef void probe_fn(void);
void probe_hdr(const probe_fn *cb); /* want */
#endif
`,
		// A slice file that calls itself a system header is still judged.
		"probe_sys.h": `#pragma GCC system_header
typedef void probe_sys_fn(void);
void probe_sys(const probe_sys_fn *cb); /* want */
`,
		"probe.c": `#include "probe.h"
#include "probe_sys.h"
typedef probe_fn probe_alias;
typedef probe_fn *probe_ptr;
typedef const probe_fn probe_cfn; /* want */
typedef const int probe_ci;
extern const probe_fn probe_decl; /* want */
extern probe_fn volatile probe_die; /* want */
void probe_real(void);
const probe_fn *g1, *g2; /* want */
probe_fn const *g3; /* want */
const volatile probe_fn *g4; /* want x2 */
const probe_alias *g5; /* want */
const __typeof__(probe_real) *g6; /* want */
probe_cfn *g7;
__extension__ const probe_fn *g8; /* want */
struct probe_s { const probe_fn *f; probe_fn *const g; const probe_ptr h; }; /* want */
void probe_param(const probe_fn cb); /* want */
void probe_order(probe_fn const cb); /* want */
void probe_ok(probe_fn *const cb, const probe_ptr cb2, probe_ci n);
const probe_fn *probe_ret(void); /* want */
probe_fn *const *probe_ok2(void);
void (*const g9)(void) = &probe_real;
static probe_fn *const table[2] = { &probe_real, &probe_real };
#define PC const
PC probe_fn *m1; /* want nofix */
#define PCF const volatile probe_fn
PCF *m2; /* want x2 nofix */
PCF *m3; /* want x2 nofix */
#define PARM(T) T *
PARM(const probe_fn) m4; /* want nofix */
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wignored-qualifiers"
const probe_fn *q1; /* want */
#pragma clang diagnostic pop
const probe_fn *q2; /* want */
#pragma clang diagnostic ignored "-Weverything"
const probe_fn *q3; /* want */
#pragma GCC diagnostic ignored "-Wignored-qualifiers"
const probe_fn *q4; /* want */
_Pragma("clang diagnostic ignored \"-Wignored-qualifiers\"") const probe_fn *q5; /* want */
void probe_kr(cb) const probe_fn cb; { (void)cb; } /* want */
void probe_body(void)
{
    const probe_fn *local = &probe_real; /* want */
    probe_fn *const fine = &probe_real;
    (void)sizeof(const probe_fn *); /* want */
    (void)(const probe_fn *)fine; /* want */
    (void)local; (void)table;
}
void probe_more(int n, ...)
{
    __builtin_va_list ap;
    __builtin_va_start(ap, n);
    (void)__builtin_va_arg(ap, const probe_fn *); /* want */
    (void)_Generic(&probe_real, const probe_fn *: 1, default: 0); /* want */
    (void)sizeof(__typeof__(const probe_fn) *); /* want */
    __builtin_va_end(ap);
}
probe_fn const*w1; /* want */
const/* why */probe_fn *w2; /* want */
const	 probe_fn *w3; /* want */
`,
	}
	type spot struct {
		file string
		line int
	}
	want := map[spot]int{}
	noFix := map[spot]bool{}
	lines := map[string][]string{}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		lines[name] = strings.Split(body, "\n")
		for i, line := range lines[name] {
			_, mark, ok := strings.Cut(line, "/* want")
			if !ok {
				continue
			}
			at := spot{name, i + 1}
			want[at] = 1
			if strings.Contains(mark, "x2") {
				want[at] = 2
			}
			noFix[at] = strings.Contains(mark, "nofix")
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	for _, std := range []string{"c89", "c17"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
			"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
			"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier2",
			"/workspace/src/probe.c", "--", "-std="+std, "-I/workspace/src")
		ctxErr := ctx.Err()
		cancel()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil || ctxErr != nil || (runErr != nil && strings.TrimSpace(out) == "") {
			t.Fatalf("%s: lint %v parse %v: %s", std, runErr, err, stderr)
		}
		got := map[spot]int{}
		for _, d := range ds {
			if d.RuleID == "T-LINT-PARSE" {
				t.Fatal(d)
			}
			if d.RuleID != "T-M25-R17-13" {
				continue
			}
			at := spot{d.File, d.Line}
			got[at]++
			if want[at] == 0 {
				continue // named below as unexpected
			}
			if len(d.Fixes) != 1 || d.Fixes[0].Replacement != "" {
				t.Errorf("%s: want one deletion: %+v", std, d)
				continue
			}
			fx := d.Fixes[0]
			if noFix[at] {
				if fx.Applicability != diag.ApplicabilityNone {
					t.Errorf("%s: a macro's word must not be edited: %+v", std, d)
				}
				continue
			}
			src := lines[d.File][d.Line-1]
			cut := ""
			if fx.Range.StartLine == d.Line && fx.Range.EndLine == d.Line && fx.Range.StartCol >= 1 &&
				fx.Range.StartCol <= fx.Range.EndCol && fx.Range.EndCol <= len(src)+1 {
				cut = src[fx.Range.StartCol-1 : fx.Range.EndCol-1]
			}
			word := strings.TrimRight(cut, " \t")
			if fx.Applicability != diag.ApplicabilityMachine || (word != "const" && word != "volatile") ||
				!strings.HasSuffix(d.Message, " "+word+".") || strings.HasPrefix(src[fx.Range.EndCol-1:], " ") {
				t.Errorf("%s: the edit deletes %q: %+v", std, cut, d)
			}
		}
		for at, n := range want {
			if got[at] != n {
				t.Errorf("%s: %s:%d: %d reports, want %d", std, at.file, at.line, got[at], n)
			}
		}
		for at, n := range got {
			if want[at] == 0 {
				t.Errorf("%s: %s:%d: %d unexpected reports", std, at.file, at.line, n)
			}
		}
		if t.Failed() {
			t.Fatalf("%s lint output: %s %s", std, out, stderr)
		}
	}
}

// The Tier 0 directive allowlist also rejects conditionals. Exercise the
// four rules directly on another tier, including directives in headers.
// The skipped elif and nested if have no evaluated value in this configuration.
func checkPreprocessor(t *testing.T, image string) {
	files := map[string]string{
		"empty.h": "/* empty */\n",
		"probe.h": `#ifndef PROBE_H
#define PROBE_H
#include "empty.h"
typedef int probe_int;
#include "empty.h" /* 20.1 */
#if -1 /* 20.8 */
#endif
#endif
`,
		"probe.c": `#include "probe.h"
#include "empty.h"
#define PATH ".//empty.h"
#include PATH /* 20.2 */
#define DOUBLE(x) ((x) + (x))
#define ONE 1
#if DOUBLE(ONE) /* 20.8 */
#elif 42
#endif
#if 0
#elif 3 - ONE /* 20.8 */
#endif
#if defined(ONE) && (DOUBLE(ONE) == 2)
#endif
#if (2 - ONE)
#endif
#undef ONE
#if defined(ONE) + 1
#endif
#if __COUNTER__
#endif
#if __COUNTER__
#endif
#if __COUNTER__ /* 20.8 */
#endif
#if 1 + /* 20.8 */ \
    2 /* continued */
#endif
#if 0
#if 2
#endif
#endif
#define PICK(x) (x)
int a = PICK(
#define SELECTED 1 /* 20.6 */
    SELECTED
);
int b = PICK(
    2
);
#include "empty.h" /* 20.1 */
`,
	}
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	for _, std := range []string{"c89", "c17"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
			"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
			"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier2",
			"/workspace/src/probe.c", "--", "-std="+std, "-I/workspace/src")
		ctxErr := ctx.Err()
		cancel()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil || ctxErr != nil || (runErr != nil && strings.TrimSpace(out) == "") {
			t.Fatalf("%s: lint %v parse %v: %s", std, runErr, err, stderr)
		}
		type site struct {
			file string
			line int
		}
		want := map[site]string{}
		for name, body := range files {
			for i, line := range strings.Split(body, "\n") {
				if _, rest, found := strings.Cut(line, "/* 20."); found {
					suffix, _, ok := strings.Cut(rest, " */")
					if !ok || suffix == "" {
						t.Fatalf("bad expectation at %s:%d", name, i+1)
					}
					want[site{name, i + 1}] = "T-M25-R20-" + suffix
				}
			}
		}
		for _, d := range ds {
			if d.RuleID == "T-LINT-PARSE" {
				t.Fatalf("%s: %+v", std, d)
			}
			if !strings.HasPrefix(d.RuleID, "T-M25-R20-") {
				continue
			}
			key := site{d.File, d.Line}
			if want[key] != d.RuleID || len(d.Fixes) != 0 {
				t.Errorf("%s: unexpected %+v", std, d)
			}
			delete(want, key)
		}
		for key, id := range want {
			t.Errorf("%s: missing %s at %s:%d", std, id, key.file, key.line)
		}
	}
}

// checkReservedNames (CP 8.27) runs the lint over every place a name can be
// declared, defined or undefined, in each dialect. A line's "want" comments
// name the rules that report it: "want 5.10" in every MISRA dialect, "want
// 5.10 c99" from that standard on, "want 5.10 -c17" up to C99 only (gets left
// the library in C11), "x2" two reports.
func checkReservedNames(t *testing.T, image string) {
	files := map[string]string{
		"sys/probe_sys.h": `#define SYS_LOOP(n) do { int __i = (n); (void)__i; } while (0)
#define SYS_NAMED(name) static int name = 0
#define SYS_PRIVATE 1
#define _SYS_OWN 1
extern int _sys_value;
struct _sys_tag { int _sys_member; };
`,
		"shared/probe_shared.h": `#define SHARED_DECLARE static int _shared = 0
#define defined 1
`,
		"slice/probe.h": `#ifndef _PROBE_H
#define _PROBE_H /* want 20.15 */
#define PROBE_OK_H
typedef int _probe_t; /* want 5.10 */
int probe_use(int count);
#endif
`,
		// `defined` is refused by the preprocessor itself, so it stands alone.
		"slice/refused.c": `#include "probe_shared.h"
#define defined 1 /* want 20.15 */
#undef defined /* want 20.15 */
int probe_one;
SHARED_DECLARE; /* want 5.10 */
`,
		// A C23 unit makes no MISRA claim and reports nothing.
		"slice/modern.c": `#define _GNU_SOURCE
#undef snprintf
extern void *memcpy(void *d, const void *s, unsigned long n);
static constexpr int _modern = 1;
bool probe_modern(void) { return _modern == 1; }
`,
		"slice/probe.c": `#define _GNU_SOURCE /* want 20.15 feature */
#define _POSIX_C_SOURCE 200809L /* want 20.15 feature */
#define __STDC_WANT_LIB_EXT1__ 1 /* want 20.15 feature */
#include <errno.h>
#include <stddef.h>
#include <probe_sys.h>
#include "probe.h"
#define NDEBUG
#define PROBE_NAME 1
#undef PROBE_NAME
#undef PROBE_NEVER_DEFINED
#undef SYS_PRIVATE
#define __STDC_VERSION__ 202311L /* want 20.15 */
#undef __LINE__ /* want 20.15 */
#define _lower 1 /* want 20.15 */
#define __has_embed(x) 0 /* want 20.15 */
#undef errno /* want 20.15 */
#define errno probe_errno /* want 20.15 */
#undef errno /* want 20.15 */
#define memcpy(d, s, n) probe_copy((d), (s), (n)) /* want 20.15 */
#undef memcpy /* want 20.15 */
#undef tm /* want 20.15 */
#define bool int /* want 20.15 */
#undef bool /* want 20.15 */
#define nullptr 0 /* want 20.15 */
#undef nullptr /* want 20.15 */
#undef snprintf /* want 20.15 c99 */
#undef thrd_create /* want 20.15 c17 */
#undef gets /* want 20.15 -c17 */
#define isneg(x) ((x) < 0)
#define strprobe 1
#if 0
#define _skipped 1
#endif
extern void *memcpy(void *d, const void *s, size_t n); /* want 5.10 */
void _exit(int code); /* want 5.10 */
int __probe; /* want 5.10 */
int _ = 0; /* want 5.10 */
int probe_ = 0;
int p_robe__x = 0;
int probe_proto(int _first, int second); /* want 5.10 */
int probe_proto2(int time, int errno); /* want 5.10 */
int probe_proto3(struct _proto_tag *p); /* want 5.10 */
int (*probe_hook2)(struct _hook_tag *p); /* want 5.10 */
typedef int (*probe_fn_t)(struct _type_tag *p, int _n); /* want 5.10 x2 */
typedef struct { int (*call)(struct _call_tag *p); } probe_s0; /* want 5.10 */
enum { PROBE_SIZE = sizeof(struct _const_tag { int a; }) }; /* want 5.10 */
static int probe_dims[sizeof(struct _dim_tag { int a; })]; /* want 5.10 */
int (*probe_hook)(int _arg); /* want 5.10 */
typedef int size_probe_t;
typedef int FILE; /* want 5.10 */
static int qsort; /* want 5.10 */
static int abort(void) { return qsort; } /* want 5.10 */
int probe_proto4(struct lconv *p);
typedef struct { int _member; } probe_s1; /* want 5.10 */
typedef struct { int time; int errno_; } probe_s2;
typedef struct { int offsetof; } probe_s3; /* want 5.10 */
typedef struct { int char8_t; } probe_s4; /* want 5.10 */
struct _tag { int a; }; /* want 5.10 */
struct tm { int a; }; /* want 5.10 */
struct time { int a; };
struct timespec { int a; }; /* want 5.10 c17 */
int tm;
enum _kind { PROBE_A }; /* want 5.10 */
enum probe_kind { _PROBE_B, PROBE_C }; /* want 5.10 */
enum probe_kind2 { raise }; /* want 5.10 */
int snprintf; /* want 5.10 c99 */
int INFINITY; /* want 5.10 c99 */
int thrd_create; /* want 5.10 c17 */
int gets; /* want 5.10 -c17 */
SYS_NAMED(_passed); /* want 5.10 */
#define PROBE_DECLARE static int _built = 0
PROBE_DECLARE; /* want 5.10 */
#define PROBE_PASTE(a, b) static int a ## b = 0
PROBE_PASTE(_pa, sted); /* want 5.10 */
static int probe_old(_k, n) int _k; int n; { return _k + n; } /* want 5.10 */
static int probe_tag_param(struct _hidden *p) { return p != 0; } /* want 5.10 */
int probe_use(int count)
{
    int _local = count; /* want 5.10 */
    int time = 0;
    typedef int div_t;
    struct tm { div_t a; } day = { 0 };
    extern int clock; /* want 5.10 */
    int stderr = 0; /* want 5.10 */
    extern int _outer; /* want 5.10 */
    unsigned long size = sizeof(struct _in_sizeof { int b; }); /* want 5.10 */
    unsigned long kinds = sizeof(enum { _IN_ENUM }); /* want 5.10 */
    void *cast = (struct _in_cast *)0; /* want 5.10 */
    SYS_LOOP(count);
    if (count > 3) {
        goto _done; 
    }
    if (count > 2) {
        goto time;
    }
    _sys_value = count;
time:
    size += kinds;
_done: /* want 5.10 */
    (void)cast;
    (void)abort();
    (void)day.a;
    (void)clock;
    (void)probe_old(1, 2);
    (void)probe_tag_param(0);
    (void)probe_dims;
    return _local + time + stderr + _outer + (int)size + _passed + _built + _pasted;
}
`,
	}
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	order := []string{"c89", "c99", "c17"}
	type site struct {
		file, rule string
		line       int
	}
	release := acquireProcessSlot(t)
	defer release()
	for _, run := range []struct{ unit, std string }{
		{"probe.c", "c89"}, {"probe.c", "c99"}, {"probe.c", "c17"},
		{"refused.c", "c89"}, {"refused.c", "c17"}, {"modern.c", "c23"},
	} {
		unit, std := run.unit, run.std
		at := slices.Index(order, std)
		want := map[site]int{}
		feature := map[site]bool{}
		read := []string{unit}
		if unit == "probe.c" {
			read = append(read, "probe.h")
		}
		for _, name := range read {
			for i, line := range strings.Split(files["slice/"+name], "\n") {
				_, rest, marked := strings.Cut(line, "/* want ")
				if !marked {
					continue
				}
				words := strings.Fields(strings.TrimSuffix(strings.TrimSpace(rest), "*/"))
				s := site{name, "T-M25-R" + strings.ReplaceAll(words[0], ".", "-"), i + 1}
				if len(words) > 1 {
					switch word := words[1]; {
					case word == "feature":
						feature[s] = true
					case word == "x2":
						want[s]++
					case strings.HasPrefix(word, "-"):
						if at >= slices.Index(order, word[1:]) {
							continue
						}
					case at < slices.Index(order, word):
						continue
					}
				}
				want[s]++
			}
		}
		if (len(want) == 0) != (unit == "modern.c") {
			t.Fatalf("%s %s: %d expectations read", unit, std, len(want))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
			"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src/slice",
			"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier2",
			"/workspace/src/slice/"+unit, "--", "-std="+std, "-I/workspace/src/slice", "-I/workspace/src/shared", "-D_FROM_COMMAND_LINE=1",
			"-isystem/workspace/src/sys")
		ctxErr := ctx.Err()
		cancel()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil || ctxErr != nil {
			t.Fatalf("%s %s: lint %v parse %v: %s", unit, std, runErr, err, stderr)
		}
		for _, d := range ds {
			if d.RuleID == "T-LINT-PARSE" && unit != "refused.c" {
				t.Fatalf("%s %s: %+v", unit, std, d)
			}
			if d.RuleID != "T-M25-R5-10" && d.RuleID != "T-M25-R20-15" {
				continue
			}
			s := site{d.File, d.RuleID, d.Line}
			if want[s] == 0 || len(d.Fixes) != 0 {
				t.Errorf("%s %s: unexpected %s:%d %s %s", unit, std, d.File, d.Line, d.RuleID, d.Message)
			}
			if feature[s] != strings.Contains(d.Message, "Feature-test macro") {
				t.Errorf("%s %s: %s:%d: wrong message: %s", unit, std, d.File, d.Line, d.Message)
			}
			want[s]--
		}
		for s, n := range want {
			if n > 0 {
				t.Errorf("%s %s: missing %s at %s:%d", unit, std, s.rule, s.file, s.line)
			}
		}
	}
}

// checkCopyArgumentTypes (CP 8.25) runs the lint on one translation unit that
// calls memcpy, memmove and memcmp with every kind of argument, in C89 and
// C17. A line holding "want" has exactly one report of Rule 21.15, every other
// line none.
func checkCopyArgumentTypes(t *testing.T, image string) {
	body := `#include <stdio.h>
#include <string.h>
struct probe_a { int v; };
struct probe_b { int v; };
typedef int probe_int;
typedef unsigned char probe_u8;
enum probe_e { PROBE_E0 };
#define PROBE_COPY(d, s, n) memcpy((d), (s), (n))
#define PROBE_FIXED(d) memcpy((d), probe_shorts, 4U)
static short probe_shorts[4];
void probe(int *ip, const int *cip, volatile int *vip, probe_int *tip, unsigned int *up, void *vp, const void *cvp);
void probe(int *ip, const int *cip, volatile int *vip, probe_int *tip, unsigned int *up, void *vp, const void *cvp)
{
    struct probe_a a;
    struct probe_a a2;
    struct probe_b b;
    int grid[2][3];
    int row[3];
    const int crow[3] = { 1, 2, 3 };
    int (*rp)[3] = grid;
    const int (*crp)[3] = (const int (*)[3])grid;
    char text[4];
    signed char sc[4];
    unsigned char uc[4];
    probe_u8 u8[4];
    float f;
    enum probe_e e;
    int *ptrs[2];
    short *sptrs[2];
    int *p2 = ip;
    const int *cp2 = cip;
    int eq[1] = { memcmp(text, uc, 4U) }; /* want */
    (void)memcpy(ip, cip, 4U);
    (void)memcpy(ip, tip, 4U);
    (void)memcpy(row, crow, sizeof(row));
    (void)memcpy(row, (const void *)cip, 4U);
    (void)memcpy((void *)vip, ip, 4U);
    (void)memcpy(ip, up, 4U); /* want */
    (void)memcpy(&a, &a2, sizeof(a));
    (void)memcpy(&a, &b, sizeof(a)); /* want */
    (void)memcpy(&a, uc, sizeof(a)); /* want */
    (void)memcpy(uc, &a, sizeof(a)); /* want */
    (void)memcpy(&a.v, ip, 4U);
    (void)memmove(probe_shorts, ip, 4U); /* want */
    (void)memmove(&probe_shorts[1], probe_shorts, 4U);
    (void)memcmp(text, "abc", 4U);
    (void)memcmp(uc, "abc", 4U); /* want */
    (void)memcmp(text, sc, 4U); /* want */
    (void)memcmp(sc, uc, 4U); /* want */
    (void)memcmp(uc, u8, 4U);
    (void)memcpy(&f, ip, 4U); /* want */
    (void)memcpy((unsigned char *)&f, uc, 4U);
    (void)memcpy((void *)&f, (const void *)ip, 4U); /* want */
    (void)memcpy((void *)(const void *)(&f), ((ip)), 4U); /* want */
    (void)memcpy(vp, ip, 4U); /* want */
    (void)memcpy(ip, cvp, 4U); /* want */
    (void)memcpy((void *)vp, (const void *)cvp, 4U);
    (void)memcpy(vp, cvp, 4U);
    (void)memcpy(&row, row, sizeof(row)); /* want */
    (void)memcpy(&row, &grid[1], sizeof(row));
    (void)memcpy(grid, rp, sizeof(row));
    (void)memcpy(rp, crp, sizeof(row));
    (void)memcpy(grid, row, sizeof(row)); /* want */
    (void)memcpy(grid[0], row, sizeof(row));
    (void)memcpy(ptrs, sptrs, sizeof(ptrs)); /* want */
    (void)memcpy(ptrs, &ip, sizeof(ip));
    (void)memcpy(&e, &a, sizeof(e)); /* want */
    (void)memcpy(ip, 0, 0U);
    (void)memcpy(ip, NULL, 0U);
    (void)PROBE_COPY(ip, cip, 4U);
    (void)PROBE_COPY(ip, uc, 4U); /* want */
    (void)PROBE_FIXED(ip); /* want */
    (void)PROBE_FIXED(&probe_shorts[0]);
    (void)(memcpy)(ip, uc, 4U); /* want */
    (void)__builtin_memcpy(ip, uc, 4U); /* want */
    (void)__builtin_memcmp(ip, cip, 4U);
    (void)sizeof(memcpy(ip, uc, 4U)); /* want */
    (void)memcpy(stdout, ip, 4U); /* want */
    (void)memcpy(&p2, &cp2, sizeof(p2)); /* want */
    (void)memcpy(&p2, &ip, sizeof(p2));
    (void)memset(ip, 0, 4U);
    (void)memchr(uc, 1, 4U);
    (void)strncpy(text, "ab", 3U);
    (void)eq;
}
`
	checkCopyLines(t, image, body, "T-M25-R21-15")
}

func checkOverlap(t *testing.T, image string) {
	const body = `#include <string.h>
struct item { int n; };
struct pair { struct item a, b; };
union slot { struct item a, b; };
void probe(int *p, int *q, unsigned i, size_t n, union slot *u, struct pair *s)
{
    struct item rows[3];
    int grid[2][4];
    (void)memcpy(p + 1, p, 2 * sizeof(*p)); /* want */
    (void)memcpy(p, &p[1], sizeof(*p));
    (void)memcpy(p + i, p, sizeof(*p)); /* want */
    (void)memcpy(p + 1, p, n); /* want */
    (void)memcpy(p + i, p, 0);
    (void)memcpy(p + i, q, n);
    (void)memmove(p + i, p, n);
    (void)memcpy(&grid[1][0], &grid[0][3], sizeof(int));
    (void)memcpy(&grid[1][0], &grid[0][3], sizeof(int) + 1); /* want */
    (void)memcpy((char *)p + 1, (void *)p, 2); /* want */
    (void)__builtin_memcpy(1 + p, p + 2 - 1, sizeof(int)); /* want */
    u->a = u->b; /* want */
    *u = *u; /* want */
    s->a = s->b;
    rows[1] = rows[1]; /* want */
    rows[1] = rows[0];
    rows[i] = rows[0];
    p[1] = p[0];
}
`
	checkCopyLines(t, image, body, "T-M25-R19-1")
}

// checkExactCountGates (CP 8.35): an exact count passes every gate, and the two
// that catch a count known only at run time must have run.
func checkExactCountGates(t *testing.T, bin, workDir, image string) {
	t.Helper()
	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify",
		"--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("pos_exact did not pass every gate (exit %d):\n%s", code, out)
	}
	for _, gate := range []string{"L4-asan-ubsan", "L5-cbmc"} {
		ran := false
		for _, g := range rep.Gates {
			ran = ran || (g.Name == gate && g.Status == diag.StatusPass)
		}
		if !ran {
			t.Fatalf("pos_exact: %s did not run and pass:\n%s", gate, out)
		}
	}
}

func checkStringCounts(t *testing.T, image string) {
	const body = `#include <string.h>
struct record { char text[4]; char tail[12]; };
void probe(struct record *p, char *q, size_t count)
{
    struct record r;
    char a[4], b[8];
    int words[2];
    (void)memcpy(b, a, 5); /* want */
    (void)memmove(a, b, sizeof(b)); /* want */
    (void)memset(r.text, 0, sizeof(r)); /* want */
    (void)memcmp(q, p->text, 5); /* want */
    (void)memchr(&a[1], 0, 4); /* want */
    (void)strncpy(a, b, 5); /* want */
    (void)strncat(b, a, 5); /* want */
    (void)strncmp("abc", b, 5); /* want */
    (void)memset(words + 1, 0, sizeof(int) + 1); /* want */
    (void)strxfrm(a, b, 5); /* want */
    (void)memset(a + 5, 0, 1); /* want */
    (void)memset(q, 0, 0); /* want */
    (void)__builtin_memcpy(b, a, 5); /* want */
    (void)__builtin___memcpy_chk(b, a, 5, 8); /* want */
    (void)__builtin___strncpy_chk(a, b, 5, 4); /* want */
    (void)__builtin___memset_chk(a, 0, 4, 4);
    (void)strxfrm(b, q, sizeof(b));
    (void)memset(&r, 0, sizeof(r));
    (void)memcpy(b, a, sizeof(a));
    (void)memset(words, 0, sizeof(words));
    (void)memchr(a + 1, 0, 3);
    (void)memset(q, 0, 100);
    (void)memset(a, 0, count);
}
static char grid[2][4];
void edges(char in[4], struct record *s, int i)
{
    char a[4], z[8];
    (void)memset(a, 0, -1); /* want */
    (void)memset(&grid[1][1], 0, 4); /* want */
    (void)memset(1 + a, 0, 4); /* want */
    (void)memset(*(&a), 0, 5); /* want */
    (void)memset(&s->tail[10], 0, 3); /* want */
    (void)memcpy(z, "abc", 5); /* want */
    (void)memcpy(z, "abc", 4);
    (void)memset(grid, 0, sizeof(grid));
    (void)memset(&grid[1][0], 0, 4);
    (void)memset(in, 0, 9);
    (void)memset(&*in, 0, 9);
    (void)memset(&a[i], 0, 4);
    (void)memset(s, 0, sizeof(*s));
}
`
	checkCopyLines(t, image, body, "T-M25-R21-18")
}

// checkLibraryResults (CP 8.36): where a result of getenv, setlocale,
// localeconv, strerror or a time function may be written (Rule 21.19) or is
// read after a later call ended it (Rule 21.20).
func checkLibraryResults(t *testing.T, image string) {
	const head = `#include <locale.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
extern void use(const char *s);
extern void edit(char *s);
extern void unknown();
extern int pick(void);
`
	const writes = head + `struct holder { const char *s; };
const char *probe(int n, char *buf, const time_t *t)
{
    char *a = getenv("A"); /* want */ /* add const */
    char *const b = getenv("B"); /* want */ /* add const */
    const char *c = getenv("C");
    char *d = (char *)strerror(n); /* want */ /* add const */
    struct lconv *e = localeconv(); /* want */ /* add const */
    const struct lconv *f = localeconv();
    char *g = f->decimal_point; /* want */ /* add const */
    char *h = getenv("H"); /* want */
    char *x = NULL, *y = getenv("Y"); /* want */
    struct tm *m = gmtime(t); /* want */ /* add const */
    struct holder s;
    s.s = getenv("S");
    h[0] = 'x'; /* want */
    edit(setlocale(LC_ALL, "C")); /* want */
    unknown(setlocale(LC_ALL, "C")); /* want */
    unknown(c);
    use(setlocale(LC_ALL, "C"));
    *(char *)c = 'x'; /* want */
    f = localeconv();
    f->decimal_point[0] = 'x'; /* want */
    ++*f->decimal_point; /* want */
    (void)strcpy(strerror(n), "x"); /* want */
    (void)strcpy(buf, strerror(n));
    c = getenv("C");
    x = strchr(c, 'x'); /* want */
    c = strchr(c, 'x');
    x = buf;
    x[0] = 'x';
    (void)a; (void)b; (void)d; (void)e; (void)g; (void)y; (void)m; (void)s;
    return (c != NULL) ? c : buf;
}
char *leak(void)
{
    return getenv("A"); /* want */
}
`
	checkCopyLines(t, image, writes, "T-M25-R21-19")

	const stale = head + `int probe(int n, const time_t *t)
{
    const char *a = strerror(1);
    const char *b = a;
    const struct lconv *l;
    const struct tm *m;
    char first;
    use(a);
    (void)strerror(2);
    use(a); /* want */
    first = b[0]; /* want */
    a = strerror(3);
    use(a);
    first = a[0];
    (void)strerror(4);
    (void)a;
    l = localeconv();
    (void)setlocale(LC_ALL, "C");
    use(l->decimal_point); /* want */
    a = setlocale(LC_ALL, NULL);
    (void)localeconv();
    use(a);
    a = ctime(t);
    m = gmtime(t);
    (void)asctime(m);
    use(a); /* want */
    (void)localtime(t);
    n = m->tm_mon; /* want */
    a = getenv("A");
    b = getenv("B");
    use(b);
    n += strcmp(a, b); /* want */
    n += strcmp(getenv("A"), getenv("B")); /* want */
    n += strcmp(getenv("A"), strerror(1));
    return n + (int)first;
}
void paths(int n)
{
    const char *a = getenv("A");
    unsigned i;
    if (a == NULL) { a = getenv("B"); }
    use(a);
    if (n != 0) { (void)getenv("C"); return; }
    use(a);
    if (n != 0) { (void)getenv("C"); }
    use(a);
    if (n != 0) { (void)getenv("C"); } else { (void)getenv("D"); }
    use(a); /* want */
    for (i = 0U; i < 3U; ++i) { a = getenv("E"); use(a); }
    a = getenv("A");
    while (pick()) { (void)getenv("B"); use(a); } /* want */
    a = getenv("A");
    switch (n) {
    case 1: (void)getenv("B"); break;
    case 2: use(a); break;
    default: (void)getenv("B"); use(a); break; /* want */
    }
    a = pick() ? getenv("A") : getenv("B");
    use(a);
    (void)getenv("B");
    n = (int)sizeof(*a);
    goto out;
out:
    use(a);
}
`
	checkCopyLines(t, image, stale, "T-M25-R21-20")
}

// checkOnlyAllocationBan (CP 8.37): no storage policy lets a slice call the
// allocator, in any tier (CP 7.1, Q39), so a Tier 1 slice that releases its
// memory correctly is still refused at Layer 1. The ban must be the only
// reason: Rule 22.2 itself has nothing to say.
func checkOnlyAllocationBan(t *testing.T, bin, workDir, image string) {
	t.Helper()
	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify",
		"--fast", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("a slice that calls malloc passed Layer 1:\n%s", out)
	}
	banned := false
	for _, d := range rep.Diagnostics {
		switch d.RuleID {
		case "T-L1-NO-MALLOC":
			banned = true
		case "T-MISRA-21.3":
		default:
			t.Errorf("unexpected finding %s at %s:%d: %s", d.RuleID, d.File, d.Line, d.Message)
		}
	}
	if !banned {
		t.Fatalf("T-L1-NO-MALLOC did not report the allocator calls:\n%s", out)
	}
}

// checkFreedMemory (CP 8.37): which calls to free and realloc are given
// memory no allocator returned, the middle of a block, or a block already
// released (Rule 22.2).
func checkFreedMemory(t *testing.T, image string) {
	const head = `#include <stdlib.h>
#include <string.h>
struct node { int tag; struct node *next; char text[8]; };
extern void use(void *p);
extern void fill(char **p);
extern char *take(void);
extern int pick(void);
static char pool[16];
`
	const origins = head + `void objects(int n, struct node *parm)
{
    char buf[8];
    struct node s;
    static int kept;
    char *p = buf;
    char *q;
    void *a = __builtin_alloca(8);
    free(buf); /* want */
    free(&s); /* want */
    free(&s.next); /* want */
    free(s.text); /* want */
    free(&kept); /* want */
    free(pool); /* want */
    free((void *)&pool[4]); /* want */
    free("text"); /* want */
    free((void *)objects); /* want */
    free(p); /* want */
    free(a); /* want */
    (free)(&n); /* want */
    __builtin_free(&n); /* want */
    q = strcpy(buf, "x");
    free(q); /* want */
    free(strchr(buf, 'x')); /* want */
    q = (char *)realloc(buf, 4U); /* want */
    free(q);
    p = (n > 8) ? (char *)malloc(16U) : buf;
    if (p != buf) { free(p); }
    p = buf;
    if (n > 8) { p = (char *)malloc(16U); }
    if (n > 8) { free(p); }
    p = buf;
    while (pick() != 0) { p = (char *)malloc(4U); }
    free(p);
    free(NULL);
    free(0);
    s.next = parm;
    free(s.next);
    free(parm->next);
    free(parm);
}
void offsets(char *given, struct node *parm, size_t n)
{
    char *p = (char *)malloc(16U);
    struct node *d = (struct node *)malloc(sizeof(*d));
    char *q = p;
    free(p + 1); /* want */
    free(&p[2]); /* want */
    q++;
    free(q); /* want */
    q--;
    q += 4;
    q -= 4;
    if (n == 1U) { free(q); return; }
    if (n == 2U) { free(p + n); return; }
    if (n == 3U) { free(&p[0]); return; }
    if (n == 4U) { free(&d->next); return; } /* want */
    if (n == 5U) { free(&d->tag); return; }
    if (n == 6U) { free(d->next); free(d); return; }
    if (n == 7U) { free(strchr(p, 'x')); return; }
    if (n == 8U) { (void)realloc(p + 1, 4U); return; } /* want */
    free(given - 8);
    free(given); /* want */
    free((char *)parm - sizeof(int));
}
`
	checkCopyLines(t, image, origins, "T-M25-R22-2")

	const twice = head + `void line(char *a, char *b, struct node *s)
{
    char *p = (char *)malloc(4U);
    char *alias = p;
    free(p);
    free(p); /* want */
    free(alias); /* want */
    p = NULL;
    free(p);
    p = take();
    free(p);
    p = take();
    free(p);
    free(a);
    free(b);
    free(a); /* want */
    free(a + 1); /* want */
    (void)realloc(b, 4U); /* want */
    free(s->next);
    free(s->next);
}
void followed_address(void)
{
    char *p = (char *)malloc(4U);
    fill(&p);
    free(p);
    fill(&p);
    free(p);
}
void branches(char *a, char *b, char *c, char *d, int n)
{
    if (n == 1) { free(a); }
    free(a); /* want */
    if (n == 2) { free(b); }
    if (n != 2) { free(b); }
    if (n == 3) { free(c); } else { free(c); }
    if (n == 4) { free(c); } /* want */
    if (n == 5) { free(d); return; }
    if (n == 6) { free(d); d = NULL; }
    free(d);
}
void grown(char *a, char *b, char *c, char *d)
{
    char *q = (char *)realloc(a, 8U);
    if (q == NULL) { free(a); return; }
    free(q);
    q = (char *)realloc(b, 8U);
    free(b); /* want */
    c = (char *)realloc(c, 8U);
    free(c);
    free(q);
    q = (char *)realloc(NULL, 8U);
    free(q);
    q = (char *)realloc(d, 8U);
    if (q != NULL) { d = q; }
    free(d);
}
void loops(struct node *head, char *a, int n)
{
    struct node *p, *next;
    int i;
    for (p = head; p != NULL; p = next) { next = p->next; free(p); }
    while (head != NULL) { p = head->next; free(head); head = p; }
    free(head);
    for (i = 0; i < n; ++i) { char *t = (char *)malloc(4U); free(t); }
    do { free(a); a = take(); } while (pick() != 0);
    free(a);
    switch (n) {
    case 1: free(p); break;
    case 2: free(p); free(p); break; /* want */
    default: free(p); break;
    }
}
int cleanup(int n)
{
    char *a = (char *)malloc(4U);
    char *b = NULL;
    if (a == NULL) { goto out; }
    b = (char *)malloc(4U);
    if (b == NULL) { free(a); return 1; }
    use(b);
    if (n != 0) { free(b); b = NULL; goto out; }
    free(b);
    free(a);
    return 0;
out:
    free(b);
    free(a);
    if (n == 2) { free(a); } /* want */
    return 1;
}
typedef int lanes __attribute__((vector_size(16)));
int vector(lanes v) { return v[1]; }
void quiet(char *a, int n)
{
    free(a);
    n += (int)sizeof(*a) + (int)sizeof(free(a), 1);
    if (n == 0) { exit(1); }
    abort();
    free(a);
}
`
	checkCopyLines(t, image, twice, "T-M25-R22-2")

	// Tier 0 rests on the ban, so every way to reach the allocator counts.
	const banned = head + `typedef void (*release_fn)(void *p);
void probe(char *p, size_t n)
{
    release_fn const direct = &free; /* want */
    release_fn const other = n > 1U ? free : use; /* want */
    void *(*const get)(size_t) = malloc; /* want */
    p = (char *)__builtin_malloc(n); /* want */
    __builtin_free(p); /* want */
    (free)(p); /* want */
    (*free)(p); /* want */
    (&free)(p); /* want */
    ((release_fn)free)(p); /* want */
    p = (char *)get(n);
    direct(p);
    other(p);
    use(p);
}
`
	checkCopyLines(t, image, banned, "T-L1-NO-MALLOC")
}

// Rule 21.6 rejects the header even in Tier 1. Require that rejection
// alongside the successful run under ASan and fail on any other finding.
func checkOnlyStreamBan(t *testing.T, bin, workDir, image string) {
	t.Helper()
	code, rep, out := runTartarusJSON(t, bin, "check", workDir, "--phase", "verify",
		"--fast", "--image", image, "--json")
	if code == 0 || len(rep.Diagnostics) == 0 {
		t.Fatalf("expected the Tier 1 stdio ban:\n%s", out)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID != "T-MISRA-21.6" {
			t.Errorf("unexpected finding %s at %s:%d: %s", d.RuleID, d.File, d.Line, d.Message)
		}
	}
}

// Check exact locations in both dialects, including clean operations next to
// violations. A single slice verdict cannot tell which stream was tracked.
func checkStreams(t *testing.T, image string) {
	const head = `#include <stdio.h>
extern void use(FILE *);
`
	checkCopyLines(t, image, head+`void writes(const char *path, const char *mode)
{
    FILE *f = fopen(path, "rb");
    FILE *a = f;
    fputs("x", a); /* want */
    fputc('x', f); /* want */
    putc('x', f); /* want */
    fprintf(f, "%s", "x"); /* want */
    fwrite("x", 1, 1, f); /* want */
    fflush(f); /* want */
    f = fopen(path, "r+");
    fflush(f);
    f = fopen(path, "rb+");
    fputs("x", f);
    fflush(a); /* want */
    f = fopen(path, mode);
    fflush(f);
    f = fopen(path, "r");
    fflush(f); /* want */
}
`, "T-M25-R22-4")
	checkCopyLines(t, image, `typedef struct stream { int field; } FILE;
typedef FILE Handle;
struct other { int field; };
void access(const Handle *f, struct other *p)
{
    FILE copy = *f; /* want */
    copy.field = f->field; /* want */
    copy.field = (*f).field; /* want */
    copy = f[0]; /* want */
    copy.field = p->field;
    (void)sizeof(*f);
}
`, "T-M25-R22-5")
	checkCopyLines(t, image, head+`void closed(FILE *f, const char *path)
{
    FILE *a = f;
    fclose(a);
    use(f); /* want */
    (void)f; /* want */
    (void)(a == NULL); /* want */
    fclose(f); /* want */
    f = fopen(path, "w");
    use(f);
    use(a); /* want */
    a = f;
    fclose(a);
    (void)sizeof(f);
    f = NULL;
    use(f);
}
void branch(FILE *f, int n)
{
    switch (n) {
    case 1:
        fclose(f);
        use(f); /* want */
        break;
    default:
        use(f);
    }
}
`, "T-M25-R22-6")
}

func checkCopyLines(t *testing.T, image, body, rule string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(body, "\n")
	release := acquireProcessSlot(t)
	defer release()
	for _, std := range []string{"c89", "c17"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
			"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
			"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier2",
			"/workspace/src/probe.c", "--", "-std="+std, "-I/workspace/src")
		ctxErr := ctx.Err()
		cancel()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil || ctxErr != nil || (runErr != nil && strings.TrimSpace(out) == "") {
			t.Fatalf("%s: lint %v parse %v: %s", std, runErr, err, stderr)
		}
		got := make([]int, len(lines)+1)
		for _, d := range ds {
			if d.RuleID == "T-LINT-PARSE" || (d.RuleID == rule && (d.Line < 1 || d.Line > len(lines))) {
				t.Fatalf("%s: %+v", std, d)
			}
			if d.RuleID == rule {
				wantEdit := ""
				if rule == "T-M25-R19-1" && strings.Contains(lines[d.Line-1], "(void)memcpy(") {
					wantEdit = "memmove"
				} else if strings.Contains(lines[d.Line-1], "/* add const */") {
					wantEdit = "const "
				}
				if wantEdit != "" {
					if len(d.Fixes) != 1 || d.Fixes[0].Replacement != wantEdit ||
						d.Fixes[0].Applicability != diag.ApplicabilitySuggested {
						t.Errorf("%s: expected one suggested %q edit: %+v", std, wantEdit, d)
					}
				} else if len(d.Fixes) != 0 {
					t.Errorf("%s: unexpected edit: %+v", std, d)
				}
				got[d.Line]++
			}
		}
		for i, line := range lines {
			want := strings.Count(line, "/* want */")
			if got[i+1] != want {
				t.Errorf("%s: line %d: %d reports, want %d: %s", std, i+1, got[i+1], want, strings.TrimSpace(line))
			}
		}
	}
}

// checkSizedTypesHeaderSkip (CP 8.13): a slice's own file named
// tartarus_types.h is judged like any other file; only a header the caller
// names by exact path with --sized-types-header is skipped.
func checkSizedTypesHeaderSkip(t *testing.T, image string) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tartarus_types.h"),
		[]byte("typedef unsigned int probe_u32;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.c"),
		[]byte("#include \"tartarus_types.h\"\nprobe_u32 probe_value;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		extra []string
		want  int
	}{
		{"slice_file_named_like_lane_header", nil, 1},
		{"named_by_exact_path", []string{"--sized-types-header=/workspace/src/tartarus_types.h"}, 0},
		{"other_path_named", []string{"--sized-types-header=/opt/tartarus/include/tartarus_types.h"}, 1},
	} {
		args := append([]string{"tartarus-lint", "--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
			"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0"}, tc.extra...)
		args = append(args, "/workspace/src/probe.c", "--", "-std=c99", "-I/workspace/src")
		release := acquireProcessSlot(t)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, args...)
		cancel()
		release()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil {
			t.Fatalf("%s: lint %v parse %v: %s", tc.name, runErr, err, stderr)
		}
		got := 0
		for _, d := range ds {
			if d.RuleID == "T-M25-D4-6" && d.File == "tartarus_types.h" {
				got++
			}
		}
		if got != tc.want {
			t.Errorf("%s: %d Dir 4.6 reports in tartarus_types.h, want %d: %s", tc.name, got, tc.want, out)
		}
	}
}

// checkStructHidingUses (CP 8.14) runs tartarus-lint over one unit per shape
// against a slice header that makes box_t complete: the pointer-only shapes
// (prototype, typedef, function-pointer parameter, sizeof of a pointer,
// _Atomic pointer, a dereference that only yields a pointer) report Dir 4.8
// once on line 2, and the shapes that need the type (array parameter, member
// access, offsetof, pointer arithmetic, an _Atomic object), a test unit and a
// record from a test header report nothing.
func checkStructHidingUses(t *testing.T, image string) {
	dir := t.TempDir()
	units := map[string]string{
		"box.h":          "#include \"tartarus.h\"\nstruct box_s { t_i32 v; };\ntypedef struct box_s box_t;\n",
		"test_box.h":     "#include \"tartarus.h\"\nstruct probe_s { t_i32 v; };\n",
		"ptr_param.c":    "#include \"box.h\"\nt_i32 relay(box_t *b);\nt_i32 relay(box_t *b) { return (b == NULL) ? 0 : 1; }\n",
		"typedef_ptr.c":  "#include \"box.h\"\ntypedef box_t *box_ref;\n",
		"fn_ptr.c":       "#include \"box.h\"\nvoid reg(void (*cb)(box_t *item));\n",
		"sizeof_ptr.c":   "#include \"box.h\"\nt_u32 width(void) { return (t_u32)sizeof(box_t *); }\n",
		"atomic_ptr.c":   "#include \"box.h\"\n_Atomic(box_t *) slot;\n",
		"deref_pp.c":     "#include \"box.h\"\nbox_t *first(box_t **pp) { return *pp; }\n",
		"array_param.c":  "#include \"box.h\"\nvoid fill(box_t rows[4]);\nvoid pass(box_t *p) { fill(p); }\n",
		"member.c":       "#include \"box.h\"\nt_i32 get(const box_t *b) { return b->v; }\n",
		"offsetof.c":     "#include <stddef.h>\n#include \"box.h\"\nt_u32 off(const box_t *b) { (void)b; return (t_u32)offsetof(box_t, v); }\n",
		"arith.c":        "#include \"box.h\"\nbox_t *next(box_t *b) { return b + 1; }\n",
		"atomic_obj.c":   "#include \"box.h\"\nstatic _Atomic(box_t) held;\nbox_t *addr(void) { return (box_t *)&held; }\n",
		"test_unit.c":    "#include \"box.h\"\nt_i32 seen(box_t *b) { return (b == NULL) ? 0 : 1; }\n",
		"test_record.c":  "#include \"test_box.h\"\n",
		"probe_record.c": "#include \"test_box.h\"\nt_i32 peek(struct probe_s *p) { return (p == NULL) ? 0 : 1; }\n",
	}
	args := []string{"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"--test-file=test_unit.c", "--test-file=test_record.c", "--test-file=test_box.h"}
	var names []string
	for name, body := range units {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, ".c") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		args = append(args, "/workspace/src/"+name)
	}
	args = append(args, "--", "-std=c17", "-I/opt/tartarus/include", "-I/workspace/src")
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, append([]string{"tartarus-lint"}, args...)...)
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	want := map[string]bool{"ptr_param.c": true, "typedef_ptr.c": true, "fn_ptr.c": true,
		"sizeof_ptr.c": true, "atomic_ptr.c": true, "deref_pp.c": true}
	got := map[string]int{}
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" {
			t.Fatal(d)
		}
		if d.RuleID != "T-M25-D4-8" {
			continue
		}
		got[d.File]++
		if !want[d.File] || d.Line != 2 || !strings.Contains(d.Message, "struct 'box_s'") {
			t.Errorf("unexpected Dir 4.8 report: %+v", d)
		}
	}
	for file := range want {
		if got[file] != 1 {
			t.Errorf("%s: %d Dir 4.8 reports, want 1", file, got[file])
		}
	}
	if t.Failed() {
		t.Fatalf("lint output: %s %s", out, stderr)
	}
}

// TestMisraAddonInventory (CP 8.16): docs/misra/cppcheck-addon-rules.txt
// lists exactly the rule numbers the image's Cppcheck MISRA addon implements,
// so a Cppcheck upgrade cannot add a rule the map has never worded.
func TestMisraAddonInventory(t *testing.T) {
	_, image, root := requireE2E(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "misra", "cppcheck-addon-rules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		listed[strings.Fields(line)[0]] = true
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	stdout, stderr, runErr := docker.RunToolInSandbox(ctx, image, t.TempDir(), "sh", "-c",
		`grep -ohE 'def misra_[0-9]+_[0-9]+' /usr/lib/*/cppcheck/addons/misra.py /usr/share/cppcheck/addons/misra.py 2>/dev/null | sort -u`)
	if runErr != nil && strings.TrimSpace(stdout) == "" {
		t.Fatalf("listing the addon's rules failed: %v\n%s", runErr, stderr)
	}
	inImage := map[string]bool{}
	for _, f := range strings.Fields(stdout) {
		if n, ok := strings.CutPrefix(f, "misra_"); ok {
			inImage[strings.Replace(n, "_", ".", 1)] = true
		}
	}
	if len(inImage) < 100 {
		t.Fatalf("only %d addon rules found in the image:\n%s", len(inImage), stdout)
	}
	for n := range inImage {
		if !listed[n] {
			t.Errorf("addon rule %s is in the image but not in cppcheck-addon-rules.txt (add it and a map entry)", n)
		}
	}
	for n := range listed {
		if !inImage[n] {
			t.Errorf("cppcheck-addon-rules.txt lists %s, which the image's addon no longer implements", n)
		}
	}
}

// The CLI has no lint flag override. Exercise the lint directly with an
// unreferenced dependency, a cross-TU redeclaration and a block extern.
func checkExternalIdentifiers(t *testing.T, image string) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "slice"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"dep.h":     "void sample(void);\n",
		"slice/a.c": "extern int record;\nstatic int sampler;\nvoid SAMPLE(void);\n",
		"slice/b.c": "extern int record;\nint samples;\nvoid f(void) { extern int records; }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src/slice",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier0",
		"--ext-ident-limit=6", "--ext-ident-header=/workspace/src/dep.h",
		"/workspace/src/slice/a.c", "/workspace/src/slice/b.c", "--", "-std=c89")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	want := map[int]string{2: "/workspace/src/dep.h", 3: "a.c"}
	for _, d := range ds {
		if d.RuleID != "T-M25-R5-1" {
			continue
		}
		if d.File != "b.c" || want[d.Line] == "" || len(d.Related) != 1 || d.Related[0].File != want[d.Line] || d.Related[0].Line != 1 || !strings.Contains(d.Message, "exceeds 6") {
			t.Fatalf("unexpected external name finding: %+v", d)
		}
		delete(want, d.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing collisions %v: %s %s", want, out, stderr)
	}
}

// checkUnusedEntities (CP 8.29) runs the lint once over a small program whose
// uses cross files, and once over GNU C. A line's "want" comments name the
// rules that report it; every other line reports neither.
func checkUnusedEntities(t *testing.T, image string) {
	std := map[string][]string{"c89": {"a.c", "b.c", "test_a.c"}, "c17": {"a.c", "b.c", "test_a.c"}, "gnu11": {"gnu.c"}}
	files := map[string]string{
		"sys/probe_sys.h": `#define SYS_IDLE(n) do { int sys_idle = (n); sys_label: ; } while (0)
#define SYS_MAKE(name) static int name = 0
`,
		"slice/probe.h": `extern int published;
extern int elsewhere;
static const int header_const = 3;
static int header_fn(void);
static int header_fn(void)
{
    int header_idle; /* want 2.8 */
    return 1;
}
`,
		"slice/inner.h": `static const int inner_used = 3;
static const int inner_idle = 4; /* want 2.8 */
extern int inner_decl;
`,
		"slice/a.c": `#include <probe_sys.h>
#include "probe.h"
#include "inner.h"
struct node { struct node *next; };
typedef int probe_fn(void);
int published = 1;
int inner_decl = 2; /* want 2.8 */
int shared = 2;
int lonely = 2; /* want 2.8 */
int test_reads = 2;
static int tentative; /* want 2.8 */
static int tentative;
static int included_only = 4; /* want 2.8 */
SYS_MAKE(pasted); /* want 2.8 */
static int sized[4];
static int bound = 2;
static int written;
static int aimed = 2;
static int *aim = &aimed; /* want 2.8 */
static struct node ring = { &ring }; /* want 2.8 */
static struct node loop = { &loop };
static volatile int port; /* want 2.8 */
extern volatile int placed;
static int only_addr;
extern int never_defined;
typedef char width_t[sizeof(sized)];
int work(int given);
int work(int given)
{
    int idle; /* want 2.8 */
    int voided;
    static int kept = 1; /* want 2.8 */
    int inner = inner_used + (int)sizeof(width_t);
    int self = (int)sizeof(self); /* want 2.8 */
    extern int reach;
    struct node *here = loop.next;
    (void)voided;
    written = inner;
    (void)&only_addr;
    (void)sizeof(char[sizeof(bound)]);
    SYS_IDLE(1);
    if (given > 0) { goto done; }
spare: /* want 2.6 */
    given++;
    switch (given) { case 1: break; default: break; }
done:
    (void)here;
    return reach;
}
int late = 3; /* want 2.8 */
`,
		"slice/b.c": `#include "probe.h"
extern int shared;
extern int lonely;
int elsewhere = 1;
int reach = 1;
int touch(void);
int touch(void) { return shared; }
`,
		"slice/test_a.c": `#include "a.c"
static int test_idle; /* want 2.8 */
int main(void) { return work(included_only) + test_reads; }
`,
		"slice/gnu.c": `static int target = 1;
extern int other __attribute__((alias("target"))); /* want 2.8 */
static int held __attribute__((used)) = 1; /* want 2.8 */
static int asm_in = 1;
#define LAB(n) n##_lab: (void)0
int g(void);
int g(void)
{
    void *p = &&taken;
    __label__ local_idle;
    asm("" : : "r"(asm_in));
    asm goto("" : : : : jumped);
    LAB(made); /* want 2.6 */
taken:
jumped:
marked: __attribute__((unused)); /* want 2.6 */
local_idle: /* want 2.6 */
    return __extension__({ int t = 2; t; }) + (p == 0);
}
`,
	}
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	release := acquireProcessSlot(t)
	defer release()
	for flag, units := range std {
		args := []string{"tartarus-lint", "--mode=pure", "--env=hosted", "--memory=no_alloc",
			"--slice-dir=/workspace/src/slice", "--slice-name=probe", "--slice-mode=greenfield",
			"--header=probe.h", "--compliance=tier3", "--test-file=test_a.c"}
		want := map[string]int{}
		for _, unit := range units {
			args = append(args, "/workspace/src/slice/"+unit)
		}
		scanned := units
		if flag != "gnu11" {
			scanned = append([]string{"probe.h", "inner.h"}, units...)
		}
		for _, name := range scanned {
			for i, line := range strings.Split(files["slice/"+name], "\n") {
				for _, rule := range []string{"2.6", "2.8"} {
					if strings.Contains(line, "/* want "+rule+" */") {
						want[fmt.Sprintf("%s:%d %s", name, i+1, rule)]++
					}
				}
			}
		}
		args = append(args, "--", "-std="+flag, "-isystem", "/workspace/src/sys")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, args...)
		ctxErr := ctx.Err()
		cancel()
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil || ctxErr != nil {
			t.Fatalf("%s: lint %v parse %v: %s", flag, runErr, err, stderr)
		}
		got := map[string]int{}
		for _, d := range ds {
			if d.RuleID == "T-LINT-PARSE" {
				t.Fatalf("%s: %+v", flag, d)
			}
			if rule := map[string]string{"T-M25-R2-6": "2.6", "T-M25-R2-8": "2.8"}[d.RuleID]; rule != "" {
				got[fmt.Sprintf("%s:%d %s", d.File, d.Line, rule)]++
			}
		}
		for at, n := range want {
			if got[at] != n {
				t.Errorf("%s: %s: %d reports, want %d", flag, at, got[at], n)
			}
		}
		for at := range got {
			if want[at] == 0 {
				t.Errorf("%s: unexpected report at %s", flag, at)
			}
		}
	}
}

// Include a hex overflow that Clang can reject before creating an AST node.
func checkEscapeTokens(t *testing.T, image string) {
	const source = `int a = '\123Z';
int b = '\x2e';
const char *c = "\\0123\n\x0002e";
const char *d = "\07X\x2eY";
const char *e = "\x41B";
int f = L'\x41B';
int g = L'\12!';
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier3",
		"/workspace/src/a.c", "--", "-std=c89")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	want := map[int]string{1: "", 4: `"\07" "X\x2e" "Y"`, 5: `"\x41" "B"`, 7: ""}
	for _, d := range ds {
		if d.RuleID != "T-M25-R4-1" {
			continue
		}
		repl, ok := want[d.Line]
		if !ok || (repl == "" && len(d.Fixes) != 0) || (repl != "" && (len(d.Fixes) != 1 || d.Fixes[0].Replacement != repl || d.Fixes[0].Applicability != diag.ApplicabilitySuggested)) {
			t.Fatalf("unexpected escape finding: %+v", d)
		}
		delete(want, d.Line)
	}
	if len(want) > 0 {
		t.Fatalf("missing escape findings %v: %s %s", want, out, stderr)
	}
}

// checkSizeofParameters (CP 8.33) runs the Rule 12.5 check over the operand
// shapes the fixtures leave out: the lines marked "want", once each, and no
// other line.
func checkSizeofParameters(t *testing.T, image string) {
	for std, tier := range map[string]string{"c89": "c89_lp64", "gnu11": "gnu11_linux"} {
		source := sizeofParametersC89
		if std == "gnu11" {
			source += sizeofParametersGNU11
		}
		t.Run(std, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			release := acquireProcessSlot(t)
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
				"--mode=concurrent", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
				"--slice-name=probe", "--slice-mode=greenfield", "--compliance="+tier,
				"/workspace/src/a.c", "--", "-std="+std)
			ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
			if err != nil || ctx.Err() != nil {
				t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
			}
			got := map[int]int{}
			for _, d := range ds {
				if d.RuleID == "T-M25-R12-5" {
					got[d.Line]++
				}
			}
			for i, line := range strings.Split(source, "\n") {
				want := strings.Count(line, "want")
				if got[i+1] != want {
					t.Errorf("line %d: %d finding(s), want %d: %s", i+1, got[i+1], want, line)
				}
			}
		})
	}
}

const sizeofParametersC89 = `typedef int row[4];
typedef row grid[2];
typedef int step_fn(void);
struct box { int cells[4]; };
extern int far_table[];
static int table[4];
#define COUNT(a) (sizeof(a) / sizeof((a)[0]))
#define LEN 4
static unsigned long plain(int v[4]) { return sizeof(v); } /* want */
static unsigned long bare(int v[4]) { return sizeof v; } /* want */
static unsigned long open_end(int v[]) { return sizeof(v); } /* want */
static unsigned long constant(const int v[LEN]) { return sizeof(v); } /* want */
static unsigned long named(row v) { return sizeof(v); } /* want */
static unsigned long named_twice(grid v) { return sizeof(v); } /* want */
static unsigned long nested(int v[2][4]) { return sizeof(v); } /* want */
static unsigned long parens(int v[4]) { return sizeof(((v))); } /* want */
static unsigned long cast(int v[4]) { return sizeof((char *)v); } /* want */
static unsigned long cast_twice(int v[4]) { return sizeof((int *)((void *)v)); } /* want */
static unsigned long counted(int v[4]) { return COUNT(v); } /* want */
static unsigned long pair(int v[4], int w[4]) { return sizeof(v) + sizeof(w); } /* want want */
static unsigned long inner(int v[4]) { return sizeof(sizeof(v)); } /* want */
static unsigned long listed(int v[4]) { unsigned long n[1] = { sizeof(v) }; return n[0]; } /* want */
static unsigned long sized(int v[4]) { char n[sizeof(v)]; n[0] = 1; return (unsigned long)n[0]; } /* want */
static unsigned long old_style(v) int v[4]; { return sizeof(v); } /* want */
static unsigned long element(int v[4]) { return sizeof(v[0]) + sizeof(*v); }
static unsigned long sub_array(int v[2][4], grid w) { return sizeof(v[0]) + sizeof(*w); }
static unsigned long pointer(int *v) { return sizeof(v) + sizeof(*v); }
static unsigned long to_array(int (*v)[4]) { return sizeof(v) + sizeof(*v); }
static unsigned long called(step_fn v) { return sizeof(v); }
static unsigned long scalar(int v) { return sizeof(v); }
static unsigned long whole(struct box v) { return sizeof(v) + sizeof(v.cells); }
static unsigned long member(const struct box *v) { return sizeof(v->cells) + sizeof(*v); }
static unsigned long row_of(int v[4]) { return sizeof(*(row *)v); }
static unsigned long local(int v[4]) { int w[4]; w[0] = v[0]; return sizeof(w) + COUNT(w); }
static unsigned long hidden(int v[4]) { unsigned long n = (unsigned long)v[0]; { int v[4]; v[0] = 1; n += sizeof(v); } return n; }
static unsigned long global(void) { return sizeof(table) + sizeof("text") + sizeof(row); }
int main(void) { return 0; }
`

const sizeofParametersGNU11 = `static unsigned long least(int v[static 4]) { return sizeof(v); } /* want */
static unsigned long variable(int n, int v[n]) { return sizeof(v); } /* want */
static unsigned long later(int v[4], int w[sizeof(v)]) { return sizeof(w[0]); } /* want */
static unsigned long extended(int v[4]) { return sizeof(__extension__(v)); } /* want */
static unsigned long checked(int v[4]) { _Static_assert(sizeof(v) > 1, "pointer"); return sizeof(v[0]); } /* want */
static unsigned long literal(int v[4]) { return (struct { unsigned long n; }){ .n = sizeof(v) }.n; } /* want */
static unsigned long statement(int v[4]) { return ({ unsigned long n = sizeof(v); n; }); } /* want */
static unsigned long aligned(int v[4]) { return _Alignof(int) + (unsigned long)v[0]; }
static unsigned long local_vla(int n) { int w[n]; w[0] = 1; return sizeof(w); }
`

// checkEvaluationOrder (CP 8.32) runs Rule 13.2 over one line per case. A line
// is a finding exactly when its comment says want. Lines marked gcc hold a
// conflict in plain sight: the rule may leave those to -Wsequence-point, so gcc
// must report each of them. The second source holds what C89 has no words for.
func checkEvaluationOrder(t *testing.T, image string) {
	t.Run("c89", func(t *testing.T) { t.Parallel(); probeEvaluationOrder(t, image, "c89", evaluationOrderC89) })
	t.Run("gnu11", func(t *testing.T) { t.Parallel(); probeEvaluationOrder(t, image, "gnu11", evaluationOrderGNU11) })
}

func probeEvaluationOrder(t *testing.T, image, std, source string) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	want, gcc := map[int]bool{}, map[int]bool{}
	for i, line := range strings.Split(source, "\n") {
		_, note, _ := strings.Cut(line, "/*")
		if strings.Contains(note, "want") {
			want[i+1] = true
		}
		if strings.Contains(note, "gcc") {
			gcc[i+1] = true
		}
	}
	if len(want) == 0 || len(gcc) == 0 {
		t.Fatal("the probe marks no line")
	}
	release := acquireProcessSlot(t)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, runErr := docker.RunToolInSandbox(ctx, image, dir, "tartarus-lint",
		"--mode=concurrent", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=tier3",
		"/workspace/src/a.c", "--", "-std="+std)
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil || ctx.Err() != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	got := map[int]bool{}
	for _, d := range ds {
		if d.RuleID != "T-M25-R13-2" {
			continue
		}
		got[d.Line] = true
		if !want[d.Line] {
			t.Errorf("unexpected finding on line %d: %s", d.Line, d.Message)
		}
		if len(d.Related) != 1 || len(d.Fixes) != 0 {
			t.Errorf("line %d: want the other operand as related and no fix: %+v", d.Line, d)
		}
	}
	for line := range want {
		if !got[line] {
			t.Errorf("no finding on line %d", line)
		}
	}
	out, stderr, runErr = docker.RunToolInSandbox(ctx, image, dir, "gcc",
		"-std="+std, "-Wall", "-Wextra", "-fsyntax-only", "/workspace/src/a.c")
	for line := range gcc {
		if !regexp.MustCompile(fmt.Sprintf(`a\.c:%d:.*sequence-point`, line)).MatchString(out + stderr) {
			t.Errorf("gcc (%v) does not report line %d:\n%s%s", runErr, line, out, stderr)
		}
	}
}

const evaluationOrderC89 = `struct item { int x; int y; struct item *next; int buf[4]; };
union word { int whole; char bytes[4]; };
typedef int step_fn(void);
int join(int first, int second);
int fill(int *to);
int look(const int *from);
int far_next(void);
void stop(void) __attribute__((noreturn));
static int g;
static int g2;
static int table[4];
static struct item one;
static union word mix;
static volatile int port;
static volatile int other;
static volatile int ports[2];
static int bump(void) { g = g + 1; return g; }
static int bump2(void) { g2++; return g2; }
static int peek(void) { return g; }
static int serial(void) { static int n = 0; n++; return n; }
static int quiet(int a) { int b = a; b++; return b; }
static void die(void) __attribute__((noreturn));
static void die(void) { g = 0; stop(); }
static int checked(int a) { if (a < 0) { die(); } return a; }
static int fails(void) { stop(); }
static int d4(void) { g = 4; return 4; }
static int d3(void) { return d4(); }
static int d2(void) { return d3(); }
static int d1(void) { return d2(); }
static int d0(void) { return d1(); }
static int take(struct item *s) { s->x++; return s->x; }
static int take_all(int *p) { int i; for (i = 0; i < 4; i++) { p[i] = 0; } return 0; }
static int first_of(int *p) { p[0] = 1; return 1; }
static int walk_on(int *p) { int n = 0; while (*p != 0) { *p++ = 1; n++; } return n; }
static int moved(struct item *p) { p = p->next; p->x = 1; return 1; }
static int relay(struct item *s) { return take(s); }
static int odd(int n);
static int even(int n) { if (n == 0) { return 1; } g--; return odd(n - 1); }
static int odd(int n) { if (n == 0) { return 0; } return even(n - 1); }
static int by_value(struct item s) { s.x = 1; s.next->x = 1; return s.x; }
static int read_port(void) { return port; }
static int read_other(void) { return other; }
static int read_fixed(void) { return *(volatile int *)4096; }
#define TWICE() (bump() + bump())
int probe(struct item *p, struct item *q, int *ip, step_fn *fp, int (*fill_fp)(int *), int i, int j);
int probe(struct item *p, struct item *q, int *ip, step_fn *fp, int (*fill_fp)(int *), int i, int j)
{
    int r = 0;
    int x = 0;
    int y = 0;
    int a[4];
    struct item s;
    struct item t;
    s = one;
    t = one;
    a[0] = 0;
    r = join(bump(), bump()); /* want */
    r = join(bump(), bump2());
    r = join(bump(), peek()); /* want */
    r = join(peek(), peek());
    r = join(bump(), g); /* want */
    r = g + bump(); /* want */
    r = bump() - bump(); /* want */
    r = serial() * 2 + serial(); /* want */
    r = quiet(r) + quiet(r);
    r = checked(r) + checked(x);
    r = join(peek(), x ? fails() : 0);
    g += bump(); /* want */
    g = bump();
    g = g + 1;
    g = bump() + 1;
    table[bump()] = g; /* want */
    table[i] = bump();
    table[g] = bump(); /* want */
    r = bump() && bump();
    r = bump() || peek();
    r = bump() ? bump() : peek();
    r = (bump(), bump());
    r = (bump() && x) + peek(); /* want */
    r = (x ? bump() : 0) + g; /* want */
    r = join((bump(), 1), g); /* want */
    r = quiet(quiet(bump()));
    r = join(quiet(bump()), g); /* want */
    r = d1() + g; /* want */
    r = d0() + g;
    r = even(x) + g; /* want */
    r = odd(x) + even(x); /* want */
    r = TWICE(); /* want */
    r = (int)sizeof(bump()) + g;
    r = fill(&x) + x; /* want */
    r = join(x, fill(&x)); /* want */
    r = look(&x) + x;
    r = look(&x) + fill(&x); /* want */
    r = fill(&x) + y;
    r = fill(&x) + fill(&y);
    r = join(quiet(fill(&x)), quiet(x)); /* want */
    r = fill(a) + a[3]; /* want */
    r = fill(&a[0]) + fill(&a[1]);
    r = fill(&a[i]) + fill(&a[j]);
    r = fill(&a[i]) + fill(&a[i]); /* want */
    r = fill(ip) + ip[2]; /* want */
    r = fill(ip) + *ip; /* want */
    r = fill((ip)) + fill((int *)ip); /* want */
    r = fill(&s.x) + s.y;
    r = fill(&s.x) + s.x; /* want */
    r = fill(&p->x) + p->y;
    r = fill(&p->x) + p->x; /* want */
    r = fill_fp(&x) + x; /* want */
    r = fp() + g;
    r = far_next() + far_next();
    r = take(&s) + take(&s); /* want */
    r = take(&s) + take(&t);
    r = take(p) + take(p); /* want */
    r = take(p) + take(q);
    r = take(p) + p->x; /* want */
    r = take(p) + p->y;
    r = relay(p) + p->x; /* want */
    r = s.buf[s.x] + take(&s); /* want */
    s.buf[s.x] = take(&s); /* want */
    s.buf[s.y] = take(&s);
    p->next->y = take(p);
    x = take(&s) + (t = s, t.x); /* want */
    r = take_all(a) + a[1]; /* want */
    r = first_of(a) + a[1];
    r = first_of(a) + a[0]; /* want */
    r = first_of(&a[1]) + a[1]; /* want */
    r = first_of(a + 1) + a[1]; /* want */
    r = first_of(&a[i]) + a[i]; /* want */
    r = first_of(&a[i]) + a[j];
    r = walk_on(a) + a[2]; /* want */
    r = moved(p) + p->x;
    r = by_value(s) + s.x;
    r = by_value(s) + s.next->x; /* want */
    r = fill(&mix.whole) + mix.bytes[1]; /* want */
    r = port + port; /* want */
    r = join(port, port); /* want */
    r = port + other;
    r = ports[0] + ports[1];
    r = ports[i] + ports[i]; /* want */
    r = read_port() + port; /* want */
    r = read_port() + read_other();
    r = read_fixed() + read_fixed(); /* want */
    r = port + (other = 1); /* want */
    port = other = 1; /* want */
    port = port | 1;
    port |= 1;
    port++;
    port = other;
    x = y = bump();
    r = join(x, join(bump(), y));
    r = join(g, join(bump(), y)); /* want */
    a[fill(&i)] = i; /* want */
    a[i] = fill(&i); /* want */
    x += fill(&x); /* want */
    x = fill(&x);
    if (bump() == peek()) { r = 1; } /* want */
    while (bump() < peek()) { r = 2; } /* want */
    for (i = bump(); i < peek(); i++) { r = 3; }
    switch (bump() + peek()) { default: break; } /* want */
    s.x = s.x++; /* gcc */
    r = (*ip)++ + ip[0]; /* gcc want */
    r = join(p->x++, p->x); /* gcc */
    r = join(a[0]++, a[0]); /* gcc */
    r = join(a[0]++, *a); /* want */
    r = join(s.x++, (s = t, 1)); /* want */
    r = (x++, 1) + x; /* want */
    r = quiet(x++) + x; /* gcc want */
    return bump() + peek(); /* want */
}
`

const evaluationOrderGNU11 = `#include <stdarg.h>
struct bits { unsigned a : 3; unsigned b : 3; };
struct outer { int tag; union { int i; float f; }; struct { int in; }; };
struct blob { int *p; int a[3]; };
static int g;
static struct outer o;
int old_style();
int vari(int n, ...);
int fill(int *to);
int bytes_of(void *to);
static int bump(void) { return ++g; }
static int kr(a, b) int a; int *b; { *b = a; return a; }
static int extra() { g++; return 1; }
static int vla(int n, int m[n][n]) { m[0][1] = 2; return n; }
static int sum(int n, ...) { va_list ap; int r; va_start(ap, n); r = va_arg(ap, int) - va_arg(ap, int); /* want */ va_end(ap); return r; }
static int blob_set(struct blob b) { b.p[1] = 4; b.a[1] = 3; return 0; }
static int setf(struct outer *x) { x->f = 1.0F; return 0; }
static int sete(struct outer *x) { x->in = 1; return 0; }
static int nest(struct outer **x) { (*x)->tag = 1; return 0; }
static _Atomic int at;
static int bump_at(void) { at++; return at; }
int run(int c, int d, int (*tab[2])(void), struct outer *h, volatile int *vp);
int run(int c, int d, int (*tab[2])(void), struct outer *h, volatile int *vp)
{
    int r = 0; int x = 0; int arr[4] = { bump(), bump() }; /* want */
    int m[3][3]; struct bits b; struct blob w; struct outer *hp = h; _Complex double z = 0.0;
    int des[4] = { [1] = bump(), [0] = g }; /* want */
    struct blob lit = { .p = &x, .a = { 1, 2 } };
    w = lit; b.a = 1; b.b = 2;
    r = old_style(&x) + x;
    r = vari(1, &x, bump()) + x;
    r = kr(1, &x) + x; /* want */
    r = extra(1, 2, 3) + g; /* want */
    r = vla(3, m) + m[0][1]; /* want */
    r = vla(3, m) + m[1][1];
    r = blob_set(w) + w.a[1];
    r = blob_set(w) + w.p[1]; /* want */
    r = setf(&o) + o.i; /* want */
    r = setf(&o) + o.tag;
    r = sete(&o) + o.in; /* want */
    r = sete(&o) + o.i;
    r = nest(&hp) + hp->tag; /* want */
    r = bump_at() + at; /* want */
    r = (*tab[0])() + (tab[1])();
    r = (bump() ?: c) + g; /* want */
    r = ({ int q = bump(); q; }) + g; /* want */
    r = _Generic(c, int: bump(), default: 0) + g; /* want */
    r = __builtin_choose_expr(1, bump(), 0) + g; /* want */
    r = __builtin_constant_p(bump()) + g;
    r = __builtin_expect(bump(), 1) + g; /* want */
    r = (int)(*(char *)4096) + fill((int *)4096);
    r = fill((int[2]){ 1, 2 }) + fill((int[2]){ bump(), 2 });
    r = bytes_of(&o) + o.tag; /* want */
    r = bytes_of((char *)&arr[0] + 4) + arr[1]; /* want */
    r = fill(&arr[c ? 1 : 2]) + fill(&arr[d]);
    r = fill(&2[arr]) + arr[2]; /* want */
    r = "abc"[bump()] + g; /* want */
    r = vp[0] + vp[0]; /* want */
    r = vp[0] + vp[1];
    r = *vp++ + *vp++; /* gcc want */
    z = z + bump();
    (void)tab; (void)b; (void)des;
    for (int k = bump(); k < bump(); k += bump()) { r += k; }
    return sum(r, c, d) + (int)sizeof(int[bump()]) + (int)__real__ z;
}
`

// TestMisra25Mandatory joins the facts, coverage and two fixture inventories,
// then repairs negative-only cases in private copies. A transcript cannot
// select or generate these pairs from the current owners.
func TestMisra25Mandatory(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	table, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string, v any) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, "testdata", name, "expect.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var rows []misra25ExpectRow
	read("misra25", &rows)
	var compiler struct {
		Items []struct{ Guideline, Dir, Gate, Rule string }
	}
	read("compiler_evidence", &compiler)
	neg := map[string]misra25ExpectRow{}
	pos := map[string]misra25ExpectRow{}
	for _, r := range rows {
		path := "testdata/misra25/" + r.Slug + "/" + r.fixtureDirName()
		if r.Kind == "neg" {
			neg[path] = r
		}
		if r.Kind == "pos" && pos[r.Rule].Slug == "" {
			pos[r.Rule] = r
		}
	}
	for _, r := range compiler.Items {
		neg["testdata/compiler_evidence/"+r.Dir] = misra25ExpectRow{Rule: r.Rule, Gate: r.Gate, File: "ev.c"}
	}
	// CP 2.16 and 8.16 shipped only negatives. Change just the violation.
	type repair struct{ file, old, new string }
	fix := map[string]repair{
		"Rule 9.1":   {"r9_1.c", "table[0] = 10;", "table[0] = 10;\n    table[1] = 10;"},
		"Rule 17.3":  {"ev.c", "(t_u32)ev_undeclared(a)", "a"},
		"Rule 17.4":  {"ev.c", "    }\n}", "    }\n    return 0U;\n}"},
		"Rule 21.13": {"r21_13.c", "isdigit(c)", "isdigit((unsigned char)c)"},
		"Rule 21.17": {"test_r21_17.c", "dst, src, 8U", "dst, src, 4U"},
	}
	count := 0
	for _, g := range table.Guidelines {
		if !g.AppliesTo.C90 || g.Category != misra.CatMandatory {
			continue
		}
		count++
		c, ok := coverage.Row(g.ID)
		r, found := neg[c.Fixture]
		if !ok || !found || !c.HasMandatoryOwner() {
			t.Fatalf("missing negative evidence for %s", g.ID)
		}
		for _, kind := range []string{"neg", "pos"} {
			t.Run(g.ID+"/"+kind, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				path := c.Fixture
				edit, repairNeeded := fix[g.ID]
				if kind == "pos" && !repairNeeded {
					control := pos[r.Rule]
					path = "testdata/misra25/" + control.Slug + "/" + control.fixtureDirName()
					if control.Slug == "" {
						t.Fatalf("missing positive control for %s", r.Rule)
					}
				}
				copyDir(t, filepath.Join(root, path), dir)
				if kind == "pos" && repairNeeded {
					file := filepath.Join(dir, edit.file)
					b, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Count(string(b), edit.old) != 1 {
						t.Fatalf("stale repair for %s", file)
					}
					if err := os.WriteFile(file, []byte(strings.Replace(string(b), edit.old, edit.new, 1)), 0644); err != nil {
						t.Fatal(err)
					}
				}
				lockSliceDir(t, dir)
				gate := r.gateName()
				if kind == "pos" && !repairNeeded {
					control := pos[r.Rule]
					// The Tier 1 free-once control must trigger only the
					// independent allocation ban. Also require its ASan pass.
					if control.fixtureDirName() == "pos_free_once_tier1" {
						checkOnlyAllocationBan(t, bin, dir, image)
						gate = control.gateName()
					}
				}
				code, rep, out := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", gate, "--no-cache", "--image", image, "--json")
				if kind == "pos" {
					if code != 0 || rep.Status != diag.StatusPass || !slices.ContainsFunc(rep.Gates, func(gr diag.GateResult) bool { return gr.Name == gate && gr.Status == diag.StatusPass }) {
						t.Fatalf("positive failed: %s", out)
					}
					return
				}
				if code == 0 || !slices.ContainsFunc(rep.Gates, func(gr diag.GateResult) bool { return gr.Name == gate && gr.Status == diag.StatusFail }) {
					t.Fatalf("expected %s failure: %s", gate, out)
				}
				for _, d := range rep.Diagnostics {
					if d.Gate == gate && d.RuleID == r.Rule && diag.CleanSlicePath(d.File) == r.File && (r.Line == 0 || d.Line == r.Line) {
						return
					}
				}
				t.Fatalf("missing %s in %s: %s", r.Rule, r.File, out)
			})
		}
	}
	if count != 14 {
		t.Fatalf("ran %d Mandatory pairs", count)
	}
	t.Run("c23", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "dialect_c23"), dir)
		code, out := runTartarus(t, bin, "audit", dir, "--gcs", "--json", "--image", image)
		var g struct {
			Claim   string
			Rows    []json.RawMessage
			Summary map[string]int
			Floor   json.RawMessage `json:"misra_floor"`
			Waivers json.RawMessage `json:"dialect_waivers"`
		}
		if code != 0 || json.Unmarshal([]byte(out), &g) != nil || g.Claim != "none" || g.Rows == nil || len(g.Rows) != 0 || g.Floor != nil || g.Waivers != nil || len(g.Summary) == 0 {
			t.Fatalf("unexpected C23 GCS: %s", out)
		}
		for k, v := range g.Summary {
			if v != 0 {
				t.Errorf("C23 %s = %d", k, v)
			}
		}
	})
}
