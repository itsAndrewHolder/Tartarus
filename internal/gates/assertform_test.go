package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/fix"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

func TestAssertForm(t *testing.T) {
	t.Run("boolean_and_int_fix", func(t *testing.T) {
		dir := t.TempDir()
		const file = "check.c"
		source := "#include <assert.h>\nvoid check(int n) {\n    assert(n > 0);\n    assert(n++);\n}\n"
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		var report diag.Report
		m := &contract.Manifest{Sources: []string{file}}
		fix.AttachAssertFormFixes(&report, dir, m)
		plan := fix.Build(report, dir, nil)
		diff, err := plan.Diff(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`+#include "tartarus.h"`, "t_assert(n > 0);", "t_assert((n++) != 0);"} {
			if !strings.Contains(diff, want) {
				t.Fatalf("fix lacks %q:\n%s", want, diff)
			}
		}
		if image := os.Getenv("TARTARUS_IMAGE"); image != "" {
			checkTypedAssertFix(t, image, dir)
		}
	})
	run := func(t *testing.T, relative string) diag.Report {
		t.Helper()
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			t.Skip("requires TARTARUS_IMAGE")
		}
		dir, err := filepath.Abs(filepath.Join("..", "..", relative))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		report, err := docker.RunInSandbox(ctx, image, dir, "verify-fast")
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	t.Run("hot_side_effect_rejected", func(t *testing.T) {
		report := run(t, "testdata/negative/69_assert_form_hot_side_effect")
		for _, d := range report.Diagnostics {
			if d.RuleID == fix.AssertFormRuleID && strings.Contains(d.Message, "side effects") {
				return
			}
		}
		t.Fatalf("missing assertion form diagnostic: %+v", report.Diagnostics)
	})
	t.Run("migrated_core_accepted", func(t *testing.T) {
		report := run(t, "core/t_sha256")
		for _, g := range report.Gates {
			if g.Name == "L1-tartarus-lint" && g.Status == diag.StatusPass {
				return
			}
		}
		t.Fatalf("migrated core lint failed: %+v", report.Diagnostics)
	})

	// CP 7.19g (Rev 8.3 Q5): bare and halting never share a proof cache key.
	t.Run("key_differs", func(t *testing.T) {
		const image = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
		setProverVersion(t, "cbmc", "6.6.0 (cbmc-6.6.0)")
		t.Cleanup(resetOutsideDigests)
		resetOutsideDigests()

		f := newProofKeyFixture(t, t.TempDir())
		keyFor := func(form opencode.FormalAssertForm, records []ProofRecord) (string, bool) {
			ctx := withProofSession(context.Background(), NewProofSession(&ProofCacheInput{ImageID: image, Records: records}))
			scope := newProofScope(ctx, "t_s", f.roots(), nil).withAssertForm(form).withWork(f.work)
			key, ok := scope.key(ctx, "prove", "cbmc", []string{"cbmc"}, f.work, f.argv(), nil)
			if !ok {
				t.Fatalf("no proof key for form %s", form)
			}
			_, hit, _ := scope.lookup(ctx, "prove", "cbmc", []string{"cbmc"}, f.work, f.argv(), nil)
			return key, hit
		}

		kHalting, _ := keyFor(opencode.FormalAssertHalting, nil)
		kBare, _ := keyFor(opencode.FormalAssertBare, nil)
		if kHalting == kBare {
			t.Fatalf("bare and halting produced the same proof key: %s", kHalting)
		}

		// A stored halting proof must hit halting and miss bare, and vice versa.
		storedHalting := []ProofRecord{{
			Schema: proofSchema, Key: kHalting, Engine: "cbmc", EngineVersion: "cbmc: 6.6.0 (cbmc-6.6.0)",
			ImageID: image, Slice: "t_s", Step: "prove", Stdout: "VERIFICATION SUCCESSFUL\n",
		}}
		if _, hit := keyFor(opencode.FormalAssertHalting, storedHalting); !hit {
			t.Fatal("stored halting proof did not hit halting")
		}
		if _, hit := keyFor(opencode.FormalAssertBare, storedHalting); hit {
			t.Fatal("stored halting proof hit bare")
		}

		storedBare := []ProofRecord{{
			Schema: proofSchema, Key: kBare, Engine: "cbmc", EngineVersion: "cbmc: 6.6.0 (cbmc-6.6.0)",
			ImageID: image, Slice: "t_s", Step: "prove", Stdout: "VERIFICATION SUCCESSFUL\n",
		}}
		if _, hit := keyFor(opencode.FormalAssertBare, storedBare); !hit {
			t.Fatal("stored bare proof did not hit bare")
		}
		if _, hit := keyFor(opencode.FormalAssertHalting, storedBare); hit {
			t.Fatal("stored bare proof hit halting")
		}
	})

	// CP 7.19g (Rev 8.3 Q5): a failing program under bare re-runs under
	// halting so diagnostics report only the true first failing site (and no
	// condition is evaluated twice in either form).
	t.Run("bare_failure_reruns_halting", func(t *testing.T) {
		incDir, err := filepath.Abs(filepath.Join("..", "..", "include"))
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("TARTARUS_INCLUDE_DIR", incDir)
		t.Setenv(envcfg.L5AssertFormEnv, "")
		t.Setenv(envcfg.L5OnlyProgramEnv, "")
		t.Setenv(envcfg.L5NoFallbackEnv, "")

		// Minimal portable slice with two assertions in sequence: site 1
		// (line 4) fails when x >= 10; site 2 (line 6) is only reachable if
		// site 1 failed without halting (under bare).
		sliceDir := filepath.Join(t.TempDir(), "t_two_sites")
		if err := os.MkdirAll(sliceDir, 0o700); err != nil {
			t.Fatal(err)
		}
		srcText := strings.Join([]string{
			"#include \"t_two_sites.h\"",
			"int two_sites_check(int x)",
			"{",
			"    t_assert(x < 10);",
			"    if (x >= 10) {",
			"        t_assert(x == 0);",
			"    }",
			"    return x;",
			"}",
			"",
		}, "\n")
		hdrText := "int two_sites_check(int x);\n"
		harnessText := "#include \"t_two_sites.h\"\nint main(void) { return two_sites_check(20); }\n"
		if err := os.WriteFile(filepath.Join(sliceDir, "t_two_sites.c"), []byte(srcText), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sliceDir, "t_two_sites.h"), []byte(hdrText), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sliceDir, "formal_two_sites.c"), []byte(harnessText), 0o600); err != nil {
			t.Fatal(err)
		}

		s1 := "t_assert(x < 10);"
		s2 := "t_assert(x == 0);"
		b1 := strings.Index(srcText, s1)
		b2 := strings.Index(srcText, s2)
		if b1 < 0 || b2 < 0 {
			t.Fatal("assertion spans not found")
		}
		id1 := fmt.Sprintf("%08x", sites.SaltedID("t_two_sites/t_two_sites.c", "two_sites_check", 1, []byte("x < 10"), nil))
		id2 := fmt.Sprintf("%08x", sites.SaltedID("t_two_sites/t_two_sites.c", "two_sites_check", 2, []byte("x == 0"), nil))

		rangesJSON, err := json.Marshal([]map[string]any{
			{"file": "t_two_sites.c", "function": "two_sites_check", "line": 4, "column": 5, "kind": "t_assert", "cond_text": "x < 10", "begin": b1, "end": b1 + len(s1), "block": false},
			{"file": "t_two_sites.c", "function": "two_sites_check", "line": 6, "column": 9, "kind": "t_assert", "cond_text": "x == 0", "begin": b2, "end": b2 + len(s2), "block": false},
		})
		if err != nil {
			t.Fatal(err)
		}

		tools := t.TempDir()
		traceFile := filepath.Join(tools, "cbmc.trace")
		fakeLint := fmt.Sprintf(`#!/bin/sh
if [ "$1" = --exports ]; then
  printf '{}\n'
  exit 0
fi
for a; do
  case "$a" in
  *t_two_sites.c)
    printf '%%s\n' '%s'
    exit 0;;
  esac
done
printf '[]\n'
`, string(rangesJSON))
		if err := os.WriteFile(filepath.Join(tools, "tartarus-lint"), []byte(fakeLint), 0o755); err != nil {
			t.Fatal(err)
		}

		fakeCBMC := fmt.Sprintf(`#!/bin/sh
src=""
for a; do
  case "$a" in
  *t_two_sites.c) src="$a";;
  esac
done
if [ -z "$src" ]; then
  echo "missing t_two_sites.c" >&2
  exit 2
fi
c1=$(grep -o 'x < 10' "$src" | wc -l)
if [ "$c1" -ne 1 ]; then
  echo "condition x < 10 evaluated $c1 times" >&2
  exit 2
fi
if grep -q '__CPROVER_assume' "$src"; then
  echo "halting" >> "%s"
  echo "[two_sites_check.assertion.1] line 4 tartarus-site-%s: FAILURE"
  echo "[two_sites_check.assertion.2] line 6 tartarus-site-%s: SUCCESS"
  echo "VERIFICATION FAILED"
  exit 10
else
  echo "bare" >> "%s"
  echo "[two_sites_check.assertion.1] line 4 tartarus-site-%s: FAILURE"
  echo "[two_sites_check.assertion.2] line 6 tartarus-site-%s: FAILURE"
  echo "VERIFICATION FAILED"
  exit 10
fi
`, traceFile, id1, id2, traceFile, id1, id2)
		if err := os.WriteFile(filepath.Join(tools, "cbmc"), []byte(fakeCBMC), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))

		origTable := assertFormTableOverride.Load()
		tab, err := ParseAssertFormTable([]byte(`{
			"schema": "l5-assert-forms/1",
			"generated_by": "test",
			"programs": [{"slice":"t_two_sites","harness":"formal_two_sites.c","backend":"default","form":"bare","halting_ms":200,"bare_ms":100,"halting_status":"pass","bare_status":"pass"}]
		}`))
		if err != nil {
			t.Fatal(err)
		}
		assertFormTableOverride.Store(tab)
		t.Cleanup(func() { assertFormTableOverride.Store(origTable) })

		m := &contract.Manifest{
			SchemaVersion:   2,
			Name:            "t_two_sites",
			Compliance:      contract.CompliancePortable,
			Header:          "t_two_sites.h",
			Sources:         []string{"t_two_sites.c"},
			FormalHarnesses: []string{"formal_two_sites.c"},
			CBMCUnwind:      4,
		}
		v := &CBMCVerifier{}
		out := v.Verify(context.Background(), sliceDir, m)

		traceRaw, err := os.ReadFile(traceFile)
		if err != nil {
			t.Fatalf("read cbmc trace: %v (gate=%+v diags=%+v)", err, out.Gate, out.Diags)
		}
		gotTrace := strings.Fields(string(traceRaw))
		if len(gotTrace) != 2 || gotTrace[0] != "bare" || gotTrace[1] != "halting" {
			t.Fatalf("cbmc invocation sequence = %v, want [bare halting]", gotTrace)
		}
		if out.Gate.Status != diag.StatusFail {
			t.Fatalf("gate status = %s, want fail", out.Gate.Status)
		}
		if len(out.Diags) != 1 {
			t.Fatalf("want exactly 1 diagnostic (the true first site), got %d: %+v", len(out.Diags), out.Diags)
		}
		d := out.Diags[0]
		if d.File != "t_two_sites/t_two_sites.c" || d.Line != 4 || !strings.Contains(d.Message, id1) {
			t.Fatalf("diagnostic = %+v, want site %s at t_two_sites/t_two_sites.c:4", d, id1)
		}
		if strings.Contains(d.Message, id2) {
			t.Fatalf("diagnostic named spurious downstream site %s: %+v", id2, d)
		}
		if out.Gate.AssertProperties[id1].Status != diag.StatusFail {
			t.Fatalf("site 1 property = %+v, want fail", out.Gate.AssertProperties[id1])
		}
		if out.Gate.AssertProperties[id2].Status == diag.StatusFail {
			t.Fatalf("downstream site 2 must not be marked fail after halting rerun: %+v", out.Gate.AssertProperties[id2])
		}
	})

	// CP 7.19g: table parsing, default halting fallback, core manifest sync,
	// and host gate cache key separation.
	t.Run("table_lookup_and_default", func(t *testing.T) {
		tab, err := DefaultAssertFormTable()
		if err != nil {
			t.Fatalf("embedded docs/bench/l5-assert-forms.json invalid: %v", err)
		}
		if got := tab.Lookup("no_such_slice", "formal_x.c", "default"); got != opencode.FormalAssertHalting {
			t.Fatalf("unknown program got %q, want halting", got)
		}

		origTable := assertFormTableOverride.Load()
		custom, err := ParseAssertFormTable([]byte(`{
			"schema": "l5-assert-forms/1",
			"generated_by": "test",
			"programs": [{"slice":"t_s","harness":"formal_s.c","backend":"default","form":"bare","halting_ms":200,"bare_ms":100,"halting_status":"pass","bare_status":"pass"}]
		}`))
		if err != nil {
			t.Fatal(err)
		}
		assertFormTableOverride.Store(custom)
		t.Cleanup(func() { assertFormTableOverride.Store(origTable) })

		t.Setenv(envcfg.L5AssertFormEnv, "")
		if got := assertFormForProgram("t_s", "formal_s.c", "default"); got != opencode.FormalAssertBare {
			t.Fatalf("table row got %q, want bare", got)
		}
		if got := assertFormForProgram("t_s", "formal_other.c", "default"); got != opencode.FormalAssertHalting {
			t.Fatalf("missing row got %q, want halting", got)
		}
		t.Setenv(envcfg.L5AssertFormEnv, "halting")
		if got := assertFormForProgram("t_s", "formal_s.c", "default"); got != opencode.FormalAssertHalting {
			t.Fatalf("env override halting got %q, want halting", got)
		}
		t.Setenv(envcfg.L5AssertFormEnv, "bare")
		if got := assertFormForProgram("t_s", "formal_other.c", "default"); got != opencode.FormalAssertBare {
			t.Fatalf("env override bare got %q, want bare", got)
		}

		if len(tab.Programs) == 0 {
			t.Fatal("embedded docs/bench/l5-assert-forms.json has no program rows")
		}
		for _, row := range tab.Programs {
			// CP 7.19g: a program runs bare only where both forms gave the
			// same verdict.
			if row.Form == opencode.FormalAssertBare && (row.BareStatus != row.HaltingStatus || row.BareStatus != diag.StatusPass) {
				t.Errorf("table row %s/%s runs bare although it gave %s, halting %s", row.Slice, row.Harness, row.BareStatus, row.HaltingStatus)
			}
			dir := filepath.Join("..", "..", "core", row.Slice)
			m, err := contract.LoadManifest(dir)
			if err != nil {
				t.Errorf("table row %s/%s: load manifest: %v", row.Slice, row.Harness, err)
				continue
			}
			known := map[string]bool{}
			for _, fh := range m.FormalHarnesses {
				known[filepath.Base(fh)] = true
			}
			if len(known) == 0 {
				for _, tf := range m.Tests {
					known[filepath.Base(tf)] = true
				}
			}
			for _, part := range strings.Split(row.Harness, "+") {
				if !known[part] {
					t.Errorf("table row %s/%s: harness %q not declared in core/%s/tartarus.json", row.Slice, row.Harness, part, row.Slice)
				}
			}
		}

		baseIn := CacheInput{Tree: "t", Image: "sha256:i", Compliance: contract.CompliancePortable}
		kDefault := Key(baseIn, "L5-cbmc")
		bareIn := baseIn
		bareIn.L5AssertForm = "bare"
		onlyIn := baseIn
		onlyIn.L5OnlyProgram = "formal_x.c@default"
		noFbIn := baseIn
		noFbIn.L5NoFallback = true
		if Key(bareIn, "L5-cbmc") == kDefault || Key(onlyIn, "L5-cbmc") == kDefault || Key(noFbIn, "L5-cbmc") == kDefault {
			t.Fatal("L5 override did not change the host gate cache key")
		}
	})
}

func checkTypedAssertFix(t *testing.T, image, dir string) {
	t.Helper()
	fixture := filepath.Join("..", "..", "testdata", "negative", "69_assert_form_hot_side_effect")
	for _, name := range []string{"check.h", "test_check.c", "tartarus.json"} {
		body, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	source := `#include "check.h"
#include <assert.h>
t_u32 asserthot_check(t_u32 n)
{
    t_bool ready = n != 0;
    assert(ready);
    return n + 1U;
}
`
	if err := os.WriteFile(filepath.Join(dir, "check.c"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := docker.RunInSandboxRaw(ctx, image, dir, "verify-fast", "--assert-fixes")
	if err != nil {
		t.Fatal(err)
	}
	var report diag.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	fix.AttachAssertFormFixes(&report, dir, m)
	diff, err := fix.Build(report, dir, fix.LockedFiles(dir, m)).Diff(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(diff, "t_assert(ready);") != 1 || strings.Contains(diff, "t_assert((ready)") {
		t.Fatalf("Boolean typedef was not preserved:\n%s\nfindings: %+v", diff, report.Diagnostics)
	}
}

// lostRows names the rows of the assert-form table for one slice that fit no
// proof of it. Such a proof runs in the default form, which may take twice as
// long, and nothing else says so.
func lostRows(tab *AssertFormTable, m *contract.Manifest) []string {
	proofs := map[assertFormKey]bool{}
	for _, p := range l5Names(m) {
		proofs[assertFormKey{slice: m.Name, harness: p.harness, backend: p.backend}] = true
	}
	var lost []string
	for _, row := range tab.Programs {
		if row.Slice == m.Name && !proofs[assertFormKey{slice: row.Slice, harness: row.Harness, backend: row.Backend}] {
			lost = append(lost, row.Harness+" with "+row.Backend)
		}
	}
	return lost
}

// TestAssertFormRowsFitProofs: a row is found by the names of the proof's files.
// CP 9.16 put two system calls of t_os in the place of one, its 12 rows fitted
// nothing any more, and a check with nothing stored took 454 s of the 480 s
// instead of 393 s.
func TestAssertFormRowsFitProofs(t *testing.T) {
	tab, err := DefaultAssertFormTable()
	if err != nil {
		t.Fatal(err)
	}
	load := func(name string) *contract.Manifest {
		dir := filepath.Join("..", "..", "core", name)
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		if m.ResolvedDeps, err = contract.ResolveDeps(dir, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	seen := map[string]bool{}
	for _, row := range tab.Programs {
		if seen[row.Slice] {
			continue
		}
		seen[row.Slice] = true
		if lost := lostRows(tab, load(row.Slice)); len(lost) > 0 {
			t.Errorf("%d row(s) for %s fit no proof of today: run scripts/measure-assert-forms.sh %s, then make build:\n%s",
				len(lost), row.Slice, row.Slice, strings.Join(lost, "\n"))
		}
	}

	// The same rows with one file more, one file fewer and two files changed
	// about: none of them fits.
	const row = `{"schema":"l5-assert-forms/1","generated_by":"test","programs":[{"slice":"t_os","harness":"formal_t_os.c","backend":%q,"form":"bare"}]}`
	m := load("t_os")
	label := backendVariants(m)[0].label
	files := strings.Split(label, "+")
	if len(files) < 3 {
		t.Fatalf("t_os has no backend with three files: %q", label)
	}
	for name, backend := range map[string]string{
		"as it is":      label,
		"one more":      label + "+t_os_sys_no_such_call.c",
		"one fewer":     strings.Join(files[1:], "+"),
		"changed about": strings.Join(append([]string{files[1], files[0]}, files[2:]...), "+"),
	} {
		one, err := ParseAssertFormTable([]byte(fmt.Sprintf(row, backend)))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(lostRows(one, m)), map[bool]int{true: 0, false: 1}[name == "as it is"]; got != want {
			t.Errorf("%s: %d lost row(s), want %d", name, got, want)
		}
	}
}
