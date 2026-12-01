package contract

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func TestRatchetHardSafetyFloorAndShrinkOnly(t *testing.T) {
	// 1. Non-ratchetable failures (e.g. ASan or GCC) MUST block baseline creation.
	unsafeRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusFail, Summary: "compile error"},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-gcc", Tool: "gcc", RuleID: "T-GCC", Severity: "error", File: "a.c", Message: "err"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Message: "m"},
		},
	}
	if _, unsafeDiags, err := BuildRatchetBaseline("demo", unsafeRep); err == nil || len(unsafeDiags) == 0 {
		t.Fatalf("expected non-ratchetable failure to block ratchet baseline")
	}

	// 2. Ratchetable-only debt builds baseline cleanly.
	debtRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail},
			{Name: "L1-cppcheck-misra", Status: diag.StatusFail},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 20, Message: "m2"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-15.7", Severity: "error", File: "a.c", Line: 30, Message: "m3"},
		},
	}
	rf, unsafeDiags, err := BuildRatchetBaseline("demo", debtRep)
	if err != nil || len(unsafeDiags) != 0 {
		t.Fatalf("unexpected error building baseline: %v (%v)", err, unsafeDiags)
	}
	if rf.TotalDebt != 3 {
		t.Fatalf("expected TotalDebt=3, got %d", rf.TotalDebt)
	}

	// 3. Same debt passes with zero shrink.
	sameEval := EvaluateRatchet(rf, debtRep)
	if !sameEval.Passed || sameEval.ShrunkBy != 0 || sameEval.BaselineAfter != 3 {
		t.Fatalf("unexpected same-debt eval: %+v", sameEval)
	}

	// 4. Shrinking debt lowers BaselineAfter and reports ShrunkBy.
	smallerRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail},
			{Name: "L1-cppcheck-misra", Status: diag.StatusPass},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
		},
	}
	shrinkEval := EvaluateRatchet(rf, smallerRep)
	if !shrinkEval.Passed || shrinkEval.ShrunkBy != 2 || shrinkEval.BaselineAfter != 1 {
		t.Fatalf("unexpected shrink eval: %+v", shrinkEval)
	}

	// 5. Adding new debt fails with T-RATCHET-REGRESSION.
	worseRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-FN-MACRO", Severity: "error", File: "a.c", Line: 2, Message: "new macro"},
		},
	}
	worseEval := EvaluateRatchet(rf, worseRep)
	if worseEval.Passed || len(worseEval.Regressions) == 0 || worseEval.Regressions[0].RuleID != "T-RATCHET-REGRESSION" {
		t.Fatalf("expected regression failure, got %+v", worseEval)
	}

	// 6. Hard safety floor: non-ratchetable runtime ASan failure NEVER gets suppressed.
	asanRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L4-asan-ubsan", Status: diag.StatusFail},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L4-asan-ubsan", Tool: "asan", RuleID: "T-L4-ASAN-UBSAN", Severity: "error", Message: "heap overflow"},
		},
	}
	asanEval := EvaluateRatchet(rf, asanRep)
	if asanEval.Passed || len(asanEval.UnsafeFailures) == 0 {
		t.Fatalf("expected hard floor failure for ASan, got %+v", asanEval)
	}
}
