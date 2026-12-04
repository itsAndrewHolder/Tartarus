package diag

import (
	"fmt"
	"strings"
	"testing"
)

// budgetReport builds a report with `repeat` copies of one finding that differ
// only by line (so their fingerprints are identical) followed by `distinct`
// findings with unique rule ids (so each gets its own fingerprint).
func budgetReport(repeat, distinct int) Report {
	rep := Report{
		Status: StatusFail,
		Phase:  PhaseVerify,
		Slice:  "budget_fixture",
		Gates: []GateResult{{
			Name:       "L1-tartarus-lint",
			Status:     StatusFail,
			DurationMs: 7,
		}},
		Diagnostics: make([]Diagnostic, 0, repeat+distinct),
	}
	for i := 0; i < repeat; i++ {
		rep.Diagnostics = append(rep.Diagnostics, Diagnostic{
			Gate:     "L1-tartarus-lint",
			Tool:     "tartarus-lint",
			RuleID:   "T-BUDGET-REPEAT",
			Severity: "error",
			File:     "slice.c",
			Line:     i + 1,
			Column:   1,
			Message:  "Recursion detected",
		})
	}
	for i := 0; i < distinct; i++ {
		rep.Diagnostics = append(rep.Diagnostics, Diagnostic{
			Gate:     "L1-tartarus-lint",
			Tool:     "tartarus-lint",
			RuleID:   fmt.Sprintf("T-BUDGET-%02d", i),
			Severity: "error",
			File:     "slice.c",
			Line:     repeat + i + 1,
			Column:   1,
			Message:  "Recursion detected",
		})
	}
	return rep
}

// TestBudgetGroups200 (D3): 200 findings that differ only by line collapse into
// one group with occurrences: 200, three further locations in related[], and a
// full pre-budget count in summary.
func TestBudgetGroups200(t *testing.T) {
	rep := budgetReport(200, 0)
	rep.SortAndDedupe()
	if len(rep.Diagnostics) != 200 {
		t.Fatalf("pre-budget diagnostics = %d, want 200", len(rep.Diagnostics))
	}

	rep.ApplyBudget(DefaultMaxDiagnostics)

	if len(rep.Diagnostics) != 1 {
		t.Fatalf("post-budget diagnostics = %d, want 1 group", len(rep.Diagnostics))
	}
	d := rep.Diagnostics[0]
	if d.Occurrences != 200 {
		t.Fatalf("occurrences = %d, want 200", d.Occurrences)
	}
	if len(d.Related) != 3 {
		t.Fatalf("related = %d locations, want 3", len(d.Related))
	}
	for i, rel := range d.Related {
		if rel.Message != "similar finding" {
			t.Fatalf("related[%d].message = %q, want %q", i, rel.Message, "similar finding")
		}
		if rel.File != "slice.c" || rel.Line <= 0 {
			t.Fatalf("related[%d] = %+v, want a slice.c location", i, rel)
		}
	}
	if d.Fingerprint == "" {
		t.Fatal("grouped diagnostic lost its fingerprint")
	}

	if rep.Summary == nil {
		t.Fatal("summary is nil after ApplyBudget")
	}
	if rep.Summary.Total != 200 {
		t.Fatalf("summary.total = %d, want 200 (pre-budget findings)", rep.Summary.Total)
	}
	if rep.Summary.Shown != 1 {
		t.Fatalf("summary.shown = %d, want 1", rep.Summary.Shown)
	}
	if rep.Summary.Truncated {
		t.Fatal("summary.truncated = true, want false (one group fits the budget)")
	}
	if got := rep.Summary.ByRule["T-BUDGET-REPEAT"]; got != 200 {
		t.Fatalf("summary.by_rule[T-BUDGET-REPEAT] = %d, want 200", got)
	}
	if got := rep.Summary.ByGate["L1-tartarus-lint"]; got != 200 {
		t.Fatalf("summary.by_gate[L1-tartarus-lint] = %d, want 200", got)
	}
	if rep.Status != StatusFail {
		t.Fatalf("status = %q, want %q", rep.Status, StatusFail)
	}

	human := rep.FormatHuman()
	if !strings.Contains(human, "+199 similar") {
		t.Fatalf("human output is missing %q:\n%s", "+199 similar", human)
	}
	if strings.Contains(human, "more findings not shown") {
		t.Fatalf("human output claims truncation for a single group:\n%s", human)
	}
}

// TestBudgetTruncates (D3): with the default budget of 50, 60 distinct findings
// show 50 groups, keep total 60 and set truncated, and FormatHuman says how many
// findings were withheld.
func TestBudgetTruncates(t *testing.T) {
	rep := budgetReport(0, 60)
	rep.SortAndDedupe()
	rep.ApplyBudget(DefaultMaxDiagnostics)

	if len(rep.Diagnostics) != DefaultMaxDiagnostics {
		t.Fatalf("post-budget diagnostics = %d, want %d", len(rep.Diagnostics), DefaultMaxDiagnostics)
	}
	if rep.Summary == nil {
		t.Fatal("summary is nil after ApplyBudget")
	}
	if rep.Summary.Total != 60 {
		t.Fatalf("summary.total = %d, want 60", rep.Summary.Total)
	}
	if rep.Summary.Shown != DefaultMaxDiagnostics {
		t.Fatalf("summary.shown = %d, want %d", rep.Summary.Shown, DefaultMaxDiagnostics)
	}
	if !rep.Summary.Truncated {
		t.Fatal("summary.truncated = false, want true")
	}
	if rep.Status != StatusFail {
		t.Fatalf("status = %q, want %q (the budget must not change status)", rep.Status, StatusFail)
	}

	human := rep.FormatHuman()
	if !strings.Contains(human, "10 more findings not shown") {
		t.Fatalf("human output is missing %q:\n%s", "10 more findings not shown", human)
	}
	if !strings.Contains(human, "--max-diagnostics 0") {
		t.Fatalf("human output does not point at --max-diagnostics 0:\n%s", human)
	}
}

// TestBudgetUnlimited (D3): --max-diagnostics 0 means unlimited.
func TestBudgetUnlimited(t *testing.T) {
	rep := budgetReport(0, 60)
	rep.SortAndDedupe()
	rep.ApplyBudget(0)

	if len(rep.Diagnostics) != 60 {
		t.Fatalf("post-budget diagnostics = %d, want 60 (0 = unlimited)", len(rep.Diagnostics))
	}
	if rep.Summary == nil {
		t.Fatal("summary is nil after ApplyBudget")
	}
	if rep.Summary.Total != 60 || rep.Summary.Shown != 60 {
		t.Fatalf("summary total/shown = %d/%d, want 60/60", rep.Summary.Total, rep.Summary.Shown)
	}
	if rep.Summary.Truncated {
		t.Fatal("summary.truncated = true, want false when the budget is unlimited")
	}
	if human := rep.FormatHuman(); strings.Contains(human, "more findings not shown") {
		t.Fatalf("human output claims truncation when unlimited:\n%s", human)
	}
}

// TestBudgetIdempotent requires a second ApplyBudget call (the same report is
// printed as human output and then re-encoded, for example) to be a no-op
// rather than double-counting the group.
func TestBudgetIdempotent(t *testing.T) {
	rep := budgetReport(200, 0)
	rep.SortAndDedupe()
	rep.ApplyBudget(DefaultMaxDiagnostics)
	rep.ApplyBudget(DefaultMaxDiagnostics)

	if len(rep.Diagnostics) != 1 {
		t.Fatalf("post-budget diagnostics = %d, want 1", len(rep.Diagnostics))
	}
	if got := rep.Diagnostics[0].Occurrences; got != 200 {
		t.Fatalf("occurrences after two ApplyBudget calls = %d, want 200", got)
	}
	if len(rep.Diagnostics[0].Related) != 3 {
		t.Fatalf("related after two ApplyBudget calls = %d, want 3", len(rep.Diagnostics[0].Related))
	}
	if rep.Summary.Total != 200 {
		t.Fatalf("summary.total after two ApplyBudget calls = %d, want 200", rep.Summary.Total)
	}
}

// TestBudgetNeverChangesStatus requires the exit-code driver to follow the full
// finding set, not the budgeted subset.
func TestBudgetNeverChangesStatus(t *testing.T) {
	for _, status := range []string{StatusPass, StatusFail, StatusSkipped, StatusAbortAndEscalate} {
		rep := budgetReport(3, 12)
		rep.Status = status
		rep.SortAndDedupe()
		rep.ApplyBudget(2)
		if rep.Status != status {
			t.Fatalf("ApplyBudget changed status %q to %q", status, rep.Status)
		}
		if rep.Summary == nil || rep.Summary.Total != 15 {
			t.Fatalf("summary.total for status %q is not the pre-budget 15: %+v", status, rep.Summary)
		}
		if len(rep.Diagnostics) != 2 {
			t.Fatalf("post-budget diagnostics for status %q = %d, want 2", status, len(rep.Diagnostics))
		}
	}
}

// TestBudgetReportValidatesSchema requires a budgeted (grouped and truncated)
// report to still satisfy schemas/report.v2.json with the CP 1.1 validator.
func TestBudgetReportValidatesSchema(t *testing.T) {
	rep := budgetReport(40, 12)
	rep.SortAndDedupe()
	rep.ApplyBudget(5)

	if rep.Summary == nil {
		t.Fatal("summary is nil after ApplyBudget")
	}
	if rep.Summary.Total != 52 {
		t.Fatalf("summary.total = %d, want 52", rep.Summary.Total)
	}
	if rep.Summary.Shown != len(rep.Diagnostics) {
		t.Fatalf("summary.shown = %d, want %d (shown groups)", rep.Summary.Shown, len(rep.Diagnostics))
	}
	if rep.Summary.Total < rep.Summary.Shown {
		t.Fatalf("summary.total (%d) < summary.shown (%d)", rep.Summary.Total, rep.Summary.Shown)
	}
	if !rep.Summary.Truncated {
		t.Fatal("summary.truncated = false, want true")
	}
	for _, d := range rep.Diagnostics {
		if d.Occurrences < 1 {
			t.Fatalf("diagnostic %s has occurrences %d, want >= 1", d.RuleID, d.Occurrences)
		}
	}

	validateReportAgainstSchema(t, rep)
}

// TestBudgetOrdering requires groups to be ordered by severity, then gate, then
// their original order.
func TestBudgetOrdering(t *testing.T) {
	rep := Report{
		Status: StatusFail,
		Phase:  PhaseVerify,
		Gates:  []GateResult{{Name: "L1-tartarus-lint", Status: StatusFail}},
		Diagnostics: []Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-INFO", Severity: "info", File: "a.c", Line: 1, Message: "info finding"},
			{Gate: "L2-cppcheck", Tool: "cppcheck", RuleID: "T-WARN-Z", Severity: "warning", File: "b.c", Line: 1, Message: "zeta finding"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-ERR-B", Severity: "error", File: "b.c", Line: 1, Message: "error finding"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-ERR-A", Severity: "error", File: "a.c", Line: 1, Message: "error finding"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-WARN-A", Severity: "warning", File: "a.c", Line: 1, Message: "alpha finding"},
		},
	}
	rep.Stamp()
	rep.ApplyBudget(0)

	var order []string
	for _, d := range rep.Diagnostics {
		order = append(order, d.RuleID)
	}
	// Errors first (same gate, so original order breaks the tie), then warnings
	// ordered by gate (L1 before L2), then info.
	want := []string{"T-ERR-B", "T-ERR-A", "T-WARN-A", "T-WARN-Z", "T-INFO"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("group order = %v, want %v", order, want)
	}
}
