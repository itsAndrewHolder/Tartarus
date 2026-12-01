package diag

import "testing"

func TestParseCppcheckXMLSuppressionsAndTranslations(t *testing.T) {
	xmlInput := `<?xml version="1.0" encoding="UTF-8"?>
<results version="2">
  <errors>
    <error id="misra-c2012-15.5" severity="style" msg="ignore prose">
      <location file="/workspace/src/ringbuf.c" line="20" column="5"/>
    </error>
    <error id="misra-c2012-8.7" severity="style" msg="ignore prose">
      <location file="/workspace/src/ringbuf.c" line="15" column="5"/>
    </error>
    <error id="misra-c2012-8.4" severity="style" msg="ignore prose">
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
	if len(diags) != 2 {
		t.Fatalf("expected 2 diagnostics (15.5 and missingIncludeSystem suppressed), got %d: %+v", len(diags), diags)
	}
	if diags[0].RuleID != "T-MISRA-8.4" || diags[0].File != "ringbuf.c" || diags[0].Line != 10 {
		t.Fatalf("unexpected first diagnostic: %+v", diags[0])
	}
	if diags[1].RuleID != "T-CPPCHECK-nullPointer" || diags[1].Line != 33 {
		t.Fatalf("unexpected second diagnostic: %+v", diags[1])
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
	mid, _, mhint := TranslateCppcheckID("misra-c2012-10.8", "ignored")
	if mid != "T-MISRA-10.8" || mhint == "" {
		t.Fatalf("expected non-empty hint for misra-c2012-10.8, got id=%q hint=%q", mid, mhint)
	}
}
