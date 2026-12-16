package diag

import (
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"os"
	"path/filepath"
	"testing"
)

func TestParseCppcheckXMLSuppressionsAndTranslations(t *testing.T) {
	xmlInput := `<?xml version="1.0" encoding="UTF-8"?>
<results version="2">
  <errors>
    <error id="` + legacyCppcheckID("15.5") + `" severity="style" msg="ignore prose">
      <location file="/workspace/src/ringbuf.c" line="20" column="5"/>
    </error>
    <error id="` + legacyCppcheckID("8.7") + `" severity="style" msg="ignore prose">
      <location file="/workspace/src/ringbuf.c" line="15" column="5"/>
    </error>
    <error id="` + legacyCppcheckID("8.4") + `" severity="style" msg="ignore prose">
      <location file="/workspace/src/ringbuf.c" line="10" column="1"/>
    </error>
    <error id="missingIncludeSystem" severity="information" msg="missing system header">
      <location file="/workspace/src/ringbuf.c" line="1" column="1"/>
    </error>
    <error id="nullPointer" severity="error" msg="Possible null pointer dereference: buf">
      <location file="/workspace/src/ringbuf.c" line="33" column="9"/>
    </error>
  </errors>
</results>`

	diags, err := ParseCppcheckXML("L1-cppcheck", xmlInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// CP 2.11: 15.5 (Disapplied) and missingIncludeSystem are dropped; 8.7 is
	// Disapplied only for header exports, so without a slice header it stays.
	if len(diags) != 3 {
		t.Fatalf("expected 3 diagnostics (15.5 and missingIncludeSystem dropped), got %d: %+v", len(diags), diags)
	}
	want := map[string]int{"T-MISRA-8.7": 15, "T-MISRA-8.4": 10, "T-CPPCHECK-nullPointer": 33}
	for _, d := range diags {
		if line, ok := want[d.RuleID]; !ok || d.Line != line || d.File != "ringbuf.c" {
			t.Fatalf("unexpected diagnostic: %+v", d)
		}
	}
}

func TestParseCompilerAndLint(t *testing.T) {
	gccOut := `/workspace/src/foo.c:14:9: error: ISO C90 forbids mixed declarations and code [-Werror=declaration-after-statement]`
	cdiags := ParseCompilerDiagnostics("L1-gcc", "gcc", gccOut)
	if len(cdiags) != 1 {
		t.Fatalf("expected 1 compiler diag, got %d", len(cdiags))
	}
	if cdiags[0].File != "foo.c" || cdiags[0].Line != 14 || cdiags[0].Column != 9 {
		t.Fatalf("unexpected compiler diag: %+v", cdiags[0])
	}

	lintJSON := `[{"rule_id":"T-L1-NO-RECURSION","severity":"error","file":"foo.c","line":8,"column":1,"message":"Recursion detected","hint":"Use loop"}]`
	ldiags, err := ParseTartarusLintJSON("L1-tartarus-lint", lintJSON)
	if err != nil {
		t.Fatalf("unexpected lint parse err: %v", err)
	}
	if len(ldiags) != 1 || ldiags[0].RuleID != "T-L1-NO-RECURSION" {
		t.Fatalf("unexpected lint diags: %+v", ldiags)
	}
}

func TestCppcheckStyleAndMisraHints(t *testing.T) {
	id, _, hint := TranslateCppcheckID("variableScope", "The scope of the variable 'x' can be reduced.")
	if id != "T-CPPCHECK-variableScope" || hint == "" {
		t.Fatalf("expected non-empty hint for variableScope, got id=%q hint=%q", id, hint)
	}
	mid, _, mhint := TranslateCppcheckID(legacyCppcheckID("10.8"), "ignored")
	if mid != "T-MISRA-10.8" || mhint == "" {
		t.Fatalf("expected non-empty hint for addon 10.8, got id=%q hint=%q", mid, mhint)
	}
}

func TestParseCppcheckXMLSmartTAssertExemption(t *testing.T) {
	dir := t.TempDir()
	src := `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
void f(const char *ptr, int x) {
    t_assert(ptr != NULL);
    t_assert(x > 0);
    if (ptr != NULL) {
        (void)x;
    }
    t_assert(1);
    x = 1UL;
}
`
	if err := os.WriteFile(filepath.Join(dir, "demo.c"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	xmlInput := `<?xml version="1.0" encoding="UTF-8"?>
<results version="2">
  <errors>
    <error id="knownConditionTrueFalse" severity="style" msg="Condition 'x>0' is always true">
      <location file="/workspace/src/demo.c" line="4" column="5"/>
    </error>
    <error id="nullPointerRedundantCheck" severity="warning" msg="Condition 'ptr!=NULL' is always true">
      <location file="/workspace/src/demo.c" line="3" column="5"/>
    </error>
    <error id="` + legacyCppcheckID("14.3") + `" severity="style" msg="invariant">
      <location file="/workspace/src/demo.c" line="3" column="5"/>
    </error>
    <error id="nullPointerRedundantCheck" severity="warning" msg="Either the condition 'ptr!=NULL' is redundant or there is possible null pointer dereference: ptr.">
      <location file="/workspace/src/demo.c" line="3" column="5"/>
    </error>
    <error id="knownConditionTrueFalse" severity="style" msg="Condition 'ptr!=NULL' is always true">
      <location file="/workspace/src/demo.c" line="5" column="9"/>
    </error>
    <error id="knownConditionTrueFalse" severity="style" msg="Condition '1' is always true">
      <location file="/workspace/src/demo.c" line="8" column="5"/>
    </error>
    <error id="` + legacyCppcheckID("10.3") + `" severity="style" msg="narrowing">
      <location file="/workspace/src/demo.c" line="9" column="9"/>
    </error>
    <error id="` + legacyCppcheckID("10.4") + `" severity="style" msg="mismatch">
      <location file="/workspace/src/demo.c" line="9" column="9"/>
    </error>
  </errors>
</results>`

	diags, err := ParseCppcheckXMLInDir("L1-cppcheck-misra", dir, xmlInput)
	if err != nil {
		t.Fatalf("ParseCppcheckXMLInDir failed: %v", err)
	}
	if len(diags) != 5 {
		t.Fatalf("expected 5 non-exempt diagnostics (3 benign t_assert skipped), got %d: %+v", len(diags), diags)
	}
	wantRules := []string{
		"T-CPPCHECK-nullPointerRedundantCheck",
		"T-CPPCHECK-knownConditionTrueFalse",
		"T-CPPCHECK-knownConditionTrueFalse",
		"T-MISRA-10.3",
		"T-MISRA-10.4",
	}
	wantLines := []int{3, 5, 8, 9, 9}
	for i := range wantRules {
		if diags[i].RuleID != wantRules[i] || diags[i].Line != wantLines[i] {
			t.Fatalf("diag[%d]: got (%s, line %d), want (%s, line %d)",
				i, diags[i].RuleID, diags[i].Line, wantRules[i], wantLines[i])
		}
	}
}

func TestCleanSlicePathStagedTree(t *testing.T) {
	for in, want := range map[string]string{
		"/tmp/tartarus-assert-397741695/tree-0/src/uninit.c":  "uninit.c",
		"/var/tmp/x/tartarus-assert-1/tree-0/slice/sub/a.c":   "sub/a.c",
		"/tmp/tartarus-assert-1/tree-1/dep/a.c":               "/tmp/tartarus-assert-1/tree-1/dep/a.c",
		"/tmp/tartarus-assert-x0123456789abcdef/tree-0/s/b.c": "b.c",
		"/workspace/src/a.c":                                  "a.c",
		"/usr/include/stdio.h":                                "/usr/include/stdio.h",
	} {
		if got := CleanSlicePath(in); got != want {
			t.Errorf("CleanSlicePath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSanitizerFingerprintIgnoresAddresses (CP 8.16): the same ASan failure
// at different ASLR addresses keeps one fingerprint; other rules keep hex.
func TestSanitizerFingerprintIgnoresAddresses(t *testing.T) {
	mk := func(rule, addr string) Diagnostic {
		return Diagnostic{RuleID: rule, Gate: "L4-asan-ubsan", File: "r.c",
			Message: "ERROR: AddressSanitizer: stack-buffer-overflow on address " + addr + " at pc " + addr}
	}
	a, b := mk("T-L4-ASAN-UBSAN", "0x7bb393c00024"), mk("T-L4-ASAN-UBSAN", "0x7fa1d2e00024")
	if computeFingerprint(a) != computeFingerprint(b) {
		t.Fatal("ASan fingerprint must not depend on the address")
	}
	if computeFingerprint(mk("T-L1-X", "0xab")) == computeFingerprint(mk("T-L1-X", "0xcd")) {
		t.Fatal("non-sanitizer fingerprints keep hex letters")
	}
}

// TestApplyBudgetAllRelated (CP 8.18): the default budget keeps three related
// locations per group; ApplyBudgetAllRelated keeps every distinct one.
func TestApplyBudgetAllRelated(t *testing.T) {
	mk := func() Report {
		var r Report
		for line := 1; line <= 6; line++ {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Gate: "g", RuleID: "R", File: "a.c", Line: line, Message: "m"})
		}
		return r
	}
	capped, all := mk(), mk()
	capped.ApplyBudget(0)
	all.ApplyBudgetAllRelated(0)
	if len(capped.Diagnostics) != 1 || len(capped.Diagnostics[0].Related) != maxRelatedPerGroup {
		t.Fatalf("default budget: %+v", capped.Diagnostics)
	}
	if len(all.Diagnostics) != 1 || len(all.Diagnostics[0].Related) != 5 || all.Diagnostics[0].Occurrences != 6 {
		t.Fatalf("all-related budget: %+v", all.Diagnostics)
	}
}
