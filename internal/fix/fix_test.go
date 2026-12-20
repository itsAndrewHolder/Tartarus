package fix

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func readTestFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

// hashTree digests every file under dir so a test can prove nothing was written.
func hashTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		sums[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("hash tree: %v", err)
	}
	return sums
}

// stampReport builds a report with one provenance-stamp diagnostic.
func stampReport(file string) diag.Report {
	return diag.Report{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusFail,
		Phase:        diag.PhaseVerify,
		Diagnostics: []diag.Diagnostic{{
			Gate:     "contract",
			Tool:     "tartarus",
			RuleID:   StampRuleID,
			Severity: "error",
			File:     file,
			Line:     1,
			Message:  "source file is missing the tartarus provenance stamp",
		}},
	}
}

func TestFixDryRunNoWrite(t *testing.T) {
	dir := t.TempDir()
	const src = "int main(void) { return 0; }\n"
	writeTestFile(t, dir, "a.c", src)
	writeTestFile(t, dir, "tartarus.json", `{"name":"slice"}`)

	stamp := StampLine("0.4.0", "hosted", "no_alloc")
	rep := stampReport("a.c")
	AttachStampFixes(&rep, dir, StampLine("0.4.0", "hosted", "no_alloc"))

	if got := len(rep.Diagnostics[0].Fixes); got != 1 {
		t.Fatalf("attached %d fixes, want 1", got)
	}
	f := rep.Diagnostics[0].Fixes[0]
	if f.Applicability != diag.ApplicabilityMachine {
		t.Errorf("applicability = %q, want %q", f.Applicability, diag.ApplicabilityMachine)
	}
	if f.ID != StampFixID {
		t.Errorf("fix id = %q, want %q", f.ID, StampFixID)
	}
	wantRange := diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 1}
	if f.Range != wantRange {
		t.Errorf("range = %+v, want %+v", f.Range, wantRange)
	}
	if f.Replacement != stamp+"\n" {
		t.Errorf("replacement = %q, want %q", f.Replacement, stamp+"\n")
	}

	locked := LockedFiles(dir, &contract.Manifest{
		Name:   "slice",
		Header: "api.h",
		Tests:  []string{"test_a.c"},
	})
	plan := Build(rep, dir, locked)
	if len(plan.Edits) != 1 || len(plan.Locked) != 0 || len(plan.Skipped) != 0 {
		t.Fatalf("plan = %d edits / %d locked / %d skipped, want 1/0/0",
			len(plan.Edits), len(plan.Locked), len(plan.Skipped))
	}

	before := hashTree(t, dir)
	diff, err := plan.Diff(dir)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if !strings.Contains(diff, "+"+StampPrefix) {
		t.Fatalf("diff does not add the stamp line:\n%s", diff)
	}
	if !strings.Contains(diff, "--- a/a.c") || !strings.Contains(diff, "+++ b/a.c") {
		t.Fatalf("diff is missing file headers:\n%s", diff)
	}
	if !strings.Contains(diff, "@@ -1,1 +1,2 @@") {
		t.Fatalf("diff is missing a hunk header:\n%s", diff)
	}
	after := hashTree(t, dir)
	if len(before) != len(after) {
		t.Fatalf("dry run changed the file set: %d -> %d files", len(before), len(after))
	}
	for name, sum := range before {
		if after[name] != sum {
			t.Errorf("dry run rewrote %s", name)
		}
	}
	if got := readTestFile(t, dir, "a.c"); got != src {
		t.Errorf("a.c changed on a dry run: %q", got)
	}
}

func TestFixOverlap(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "b.c", "abcdef\n")

	machineFix := func(id string, r diag.Range, repl string) diag.Fix {
		return diag.Fix{ID: id, Range: r, Replacement: repl, Applicability: diag.ApplicabilityMachine}
	}
	rep := diag.Report{Diagnostics: []diag.Diagnostic{
		{
			Gate: "verify", Tool: "tartarus", RuleID: "T-X-ONE", Severity: "error",
			File: "b.c", Line: 1, Message: "one",
			Fixes: []diag.Fix{machineFix("one", diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 4}, "XY")},
		},
		{
			Gate: "verify", Tool: "tartarus", RuleID: "T-X-TWO", Severity: "error",
			File: "b.c", Line: 1, Message: "two",
			Fixes: []diag.Fix{machineFix("two", diag.Range{StartLine: 1, StartCol: 2, EndLine: 1, EndCol: 5}, "ZZ")},
		},
	}}

	plan := Build(rep, dir, map[string]bool{})
	if len(plan.Edits) != 1 {
		t.Fatalf("got %d edits, want 1: %+v", len(plan.Edits), plan.Edits)
	}
	if len(plan.Skipped) != 1 {
		t.Fatalf("got %d skipped, want 1: %v", len(plan.Skipped), plan.Skipped)
	}
	if plan.Edits[0].Fix.ID != "one" {
		t.Errorf("kept fix %q, want the first in report order (\"one\")", plan.Edits[0].Fix.ID)
	}
	if !strings.Contains(plan.Skipped[0], "two") {
		t.Errorf("skip reason does not name the dropped fix: %q", plan.Skipped[0])
	}

	if err := plan.Apply(dir); err != nil {
		t.Fatalf("apply: %v", err)
	}
	got := readTestFile(t, dir, "b.c")
	if got != "XYdef\n" {
		t.Errorf("content = %q, want %q", got, "XYdef\n")
	}
	if strings.Contains(got, "ZZ") {
		t.Errorf("overlapping fix was applied: %q", got)
	}

	// Two insertions at the same point overlap as well.
	t.Run("insertions at same point", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, "c.c", "abc\n")
		ins := diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 1}
		rep := diag.Report{Diagnostics: []diag.Diagnostic{
			{Gate: "verify", Tool: "tartarus", RuleID: "T-X-A", Severity: "error", File: "c.c", Line: 1,
				Message: "a", Fixes: []diag.Fix{machineFix("ins-a", ins, "A")}},
			{Gate: "verify", Tool: "tartarus", RuleID: "T-X-B", Severity: "error", File: "c.c", Line: 1,
				Message: "b", Fixes: []diag.Fix{machineFix("ins-b", ins, "B")}},
		}}
		plan := Build(rep, dir, map[string]bool{})
		if len(plan.Edits) != 1 || len(plan.Skipped) != 1 {
			t.Fatalf("insertions at the same point: %d edits / %d skipped, want 1/1",
				len(plan.Edits), len(plan.Skipped))
		}
		if err := plan.Apply(dir); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got := readTestFile(t, dir, "c.c"); got != "Aabc\n" {
			t.Errorf("content = %q, want %q", got, "Aabc\n")
		}
	})
}

func TestFixLockedRefused(t *testing.T) {
	dir := t.TempDir()
	const header = "/* api */\n"
	writeTestFile(t, dir, "api.h", header)
	writeTestFile(t, dir, "tartarus.json", `{"name":"slice"}`)

	m := &contract.Manifest{
		Name:            "slice",
		Header:          "api.h",
		Tests:           []string{"test_a.c"},
		FormalHarnesses: []string{"harness.c"},
	}
	locked := LockedFiles(dir, m)
	for _, want := range []string{
		contract.ManifestFilename,
		contract.LockFilename,
		contract.StateFilename,
		"api.h",
		"test_a.c",
		"harness.c",
	} {
		if !locked[want] {
			t.Errorf("%s is not locked", want)
		}
	}

	rep := diag.Report{Diagnostics: []diag.Diagnostic{{
		Gate: "verify", Tool: "tartarus", RuleID: "T-X-HDR", Severity: "error",
		File: "api.h", Line: 1, Message: "header finding",
		Fixes: []diag.Fix{{
			ID:            "hdr",
			Range:         diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 2},
			Replacement:   "x",
			Applicability: diag.ApplicabilityMachine,
		}},
	}}}

	plan := Build(rep, dir, locked)
	if len(plan.Edits) != 0 {
		t.Fatalf("got %d edits for a locked file, want 0: %+v", len(plan.Edits), plan.Edits)
	}
	if len(plan.Locked) != 1 {
		t.Fatalf("got %d locked diagnostics, want 1", len(plan.Locked))
	}
	d := plan.Locked[0]
	if d.RuleID != LockedRuleID || d.Gate != "fix" || d.Tool != "tartarus" || d.Severity != "error" {
		t.Errorf("locked diagnostic = %+v, want rule %s from gate fix/tool tartarus/severity error",
			d, LockedRuleID)
	}
	if d.File != "api.h" || d.Line != 1 {
		t.Errorf("locked diagnostic points at %s:%d, want api.h:1", d.File, d.Line)
	}
	if !strings.Contains(d.Message, "api.h is locked by the L0 contract") {
		t.Errorf("locked message = %q", d.Message)
	}

	diff, err := plan.Diff(dir)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if diff != "" {
		t.Errorf("locked plan produced a diff:\n%s", diff)
	}
	if got := readTestFile(t, dir, "api.h"); got != header {
		t.Errorf("locked header was modified: %q", got)
	}
}

func TestFixApplyStamp(t *testing.T) {
	t.Run("insert", func(t *testing.T) {
		dir := t.TempDir()
		const src = "int x;\nint y;\n"
		writeTestFile(t, dir, "d.c", src)

		stamp := StampLine("0.4.0", "freestanding", "explicit_allocator")
		rep := stampReport("d.c")
		AttachStampFixes(&rep, dir, StampLine("0.4.0", "freestanding", "explicit_allocator"))
		plan := Build(rep, dir, map[string]bool{})
		if len(plan.Edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(plan.Edits))
		}
		if err := plan.Apply(dir); err != nil {
			t.Fatalf("apply: %v", err)
		}
		got := readTestFile(t, dir, "d.c")
		if want := stamp + "\n" + src; got != want {
			t.Errorf("content = %q, want %q", got, want)
		}
		if n := strings.Count(got, StampPrefix); n != 1 {
			t.Errorf("file carries %d stamps, want 1:\n%s", n, got)
		}
	})

	t.Run("replace stale stamp", func(t *testing.T) {
		dir := t.TempDir()
		stale := StampLine("0.0.1", "hosted", "no_alloc")
		const rest = "int x;\n"
		writeTestFile(t, dir, "e.c", stale+"\n"+rest)

		fresh := StampLine("0.4.0", "hosted", "no_alloc")
		rep := stampReport("e.c")
		AttachStampFixes(&rep, dir, StampLine("0.4.0", "hosted", "no_alloc"))
		plan := Build(rep, dir, map[string]bool{})
		if len(plan.Edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(plan.Edits))
		}
		if got := plan.Edits[0].Fix.Replacement; got != fresh {
			t.Errorf("replacement = %q, want %q", got, fresh)
		}
		if err := plan.Apply(dir); err != nil {
			t.Fatalf("apply: %v", err)
		}
		got := readTestFile(t, dir, "e.c")
		if want := fresh + "\n" + rest; got != want {
			t.Errorf("content = %q, want %q", got, want)
		}
		if n := strings.Count(got, StampPrefix); n != 1 {
			t.Errorf("file carries %d stamps, want 1:\n%s", n, got)
		}
		if strings.Contains(got, "version=0.0.1") {
			t.Errorf("stale stamp survived:\n%s", got)
		}
	})
}

func TestRelPath(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ in, want string }{
		{"/workspace/src/a.c", "a.c"},
		{"/workspace/src/sub/a.c", "sub/a.c"},
		{"/workspace/a.c", "a.c"},
		{"/src/a.c", "a.c"},
		{"./a.c", "a.c"},
		{filepath.Join(dir, "a.c"), "a.c"},
	}
	for _, tc := range cases {
		if got := RelPath(dir, tc.in); got != tc.want {
			t.Errorf("RelPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestStampLineV2 (CP 3.8): schema_version 2 manifests get the schema=2
// stamp; a non-portable reason is put on one line and cannot close the
// comment early.
func TestStampLineV2(t *testing.T) {
	if got, want := StampFor("0.4.0", 2, "hosted", "no_alloc", "portable", ""),
		"/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc compliance=portable */"; got != want {
		t.Fatalf("portable: got %q want %q", got, want)
	}
	got := StampFor("0.4.0", 2, "hosted", "no_alloc", "gnu11_linux", "uses epoll\n for */ the loop")
	want := "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=gnu11_linux reason=uses epoll for * / the loop */"
	if got != want {
		t.Fatalf("non-portable: got %q want %q", got, want)
	}
	if got := StampFor("0.4.0", 1, "hosted", "no_alloc", "portable", ""); got != StampLine("0.4.0", "hosted", "no_alloc") {
		t.Fatalf("schema_version 1 must keep the schema=1 stamp, got %q", got)
	}
}

func TestLockedFilesIncludesTierRatchet(t *testing.T) {
	locked := LockedFiles(t.TempDir(), nil)
	if !locked[contract.TierRatchetFilename] {
		t.Fatalf("LockedFiles must protect %s from mechanical fix edits, got %v", contract.TierRatchetFilename, locked)
	}
}

func TestFixSuggestedNeverApplied(t *testing.T) {
	dir := t.TempDir()
	const src = "void f(void) {\n    step();\n}\n"
	writeTestFile(t, dir, "a.c", src)

	rep := diag.Report{Diagnostics: []diag.Diagnostic{{
		Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-M25-R17-7",
		Severity: "error", File: "a.c", Line: 2,
		Message: "Discarded return value of 'step' (t_u32).",
		Fixes: []diag.Fix{{
			ID:            "T-M25-R17-7-void-cast",
			Range:         diag.Range{StartLine: 2, StartCol: 5, EndLine: 2, EndCol: 5},
			Replacement:   "(void)",
			Applicability: diag.ApplicabilitySuggested,
		}},
	}}}

	plan := Build(rep, dir, map[string]bool{})
	if len(plan.Edits) != 0 || len(plan.Locked) != 0 {
		t.Fatalf("suggested fix must not enter machine edits or locked: edits=%d locked=%d",
			len(plan.Edits), len(plan.Locked))
	}
	if len(plan.Suggested) != 1 || plan.Suggested[0].RuleID != "T-M25-R17-7" {
		t.Fatalf("expected 1 suggested fix, got %+v", plan.Suggested)
	}
	diff, err := plan.Diff(dir)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if diff != "" {
		t.Fatalf("machine Diff must be empty for suggested-only plan, got:\n%s", diff)
	}
	suggDiff, err := plan.SuggestedDiff(dir)
	if err != nil {
		t.Fatalf("SuggestedDiff: %v", err)
	}
	if !strings.Contains(suggDiff, "+    (void)step();") {
		t.Fatalf("SuggestedDiff missing (void) insertion:\n%s", suggDiff)
	}
	before := hashTree(t, dir)
	if err := plan.Apply(dir); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	after := hashTree(t, dir)
	if before["a.c"] != after["a.c"] || readTestFile(t, dir, "a.c") != src {
		t.Fatalf("Apply modified a file for a suggested-only plan")
	}
}

// TestMachineFixRulesHaveFixtures (CP 8.18): a rule may claim a machine fix
// only with a fixture the e2e TestFix applies: testdata/fix/<rule>/before and
// after, which must differ (a fixture that changes nothing proves nothing).
// Fixtures of a suggested fix (CP 8.40) are the opposite: --apply must leave
// them alone, so before and after are the same.
func TestMachineFixRulesHaveFixtures(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "fix")
	n := 0
	for _, doc := range diag.AllRegisteredRules() {
		if doc.FixKind != diag.FixKindMachine {
			continue
		}
		n++
		before, after := stageFiles(t, root, doc.ID, "before"), stageFiles(t, root, doc.ID, "after")
		if len(before) == 0 || len(after) == 0 {
			t.Errorf("%s claims a machine fix but lacks testdata/fix/%s/{before,after} fixtures", doc.ID, doc.ID)
		} else if maps.Equal(before, after) {
			t.Errorf("%s: before and after are identical", doc.ID)
		}
	}
	if n == 0 {
		t.Fatal("no machine-fix rules found: the registry walk is broken")
	}
	// A producer's rule needs a fixture too, suggested ones included (CP 8.40).
	for _, id := range ProducerRules() {
		if _, err := os.Stat(filepath.Join(root, id, "before")); err != nil {
			t.Errorf("%s has a fix producer but no testdata/fix/%s fixture", id, id)
		}
	}
	// Every fixture directory names a registered rule (no stale fixtures). A
	// suggested fix is never applied, so its before and after are the same.
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		doc, ok := diag.LookupRule(e.Name())
		if ok && doc.FixKind == diag.FixKindMachine {
			continue
		}
		if !ok || doc.FixKind != diag.FixKindSuggested {
			t.Errorf("testdata/fix/%s: not a registered rule with a fix", e.Name())
			continue
		}
		before, after := stageFiles(t, root, doc.ID, "before"), stageFiles(t, root, doc.ID, "after")
		if len(before) == 0 || !maps.Equal(before, after) {
			t.Errorf("%s: a suggested fix is never applied, so before and after must be the same files", doc.ID)
		}
	}
}

// stageFiles reads one stage of a fix fixture: file name -> content, empty when
// the directory does not exist.
func stageFiles(t *testing.T, root, rule, stage string) map[string]string {
	t.Helper()
	files := map[string]string{}
	ents, err := os.ReadDir(filepath.Join(root, rule, stage))
	if err != nil {
		return files
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(root, rule, stage, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(b)
	}
	return files
}
