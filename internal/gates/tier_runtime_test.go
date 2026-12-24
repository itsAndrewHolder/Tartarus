package gates

import (
	"maps"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestApplyTierMatrixPortableUnchanged pins the no-change guarantee for Tier 0:
// a portable slice keeps every result and every finding as it came in.
func TestApplyTierMatrixPortableUnchanged(t *testing.T) {
	results := []diag.GateResult{
		{Name: "L1-gcc", Status: diag.StatusFail, Summary: "gcc rejected the slice"},
		{Name: "L2-dos", Status: diag.StatusPass, Summary: "16-bit lane clean"},
	}
	diags := []diag.Diagnostic{
		{Gate: "L1-gcc", Tool: "gcc", RuleID: "T-GCC", Severity: "error", Message: "boom"},
	}
	for _, compliance := range []string{contract.CompliancePortable, ""} {
		gotGates, gotDiags := applyTierMatrix(compliance, results, diags)
		if len(gotGates) != len(results) {
			t.Fatalf("compliance %q: %d gates, want %d", compliance, len(gotGates), len(results))
		}
		for i, g := range gotGates {
			if g.Status != results[i].Status || g.Summary != results[i].Summary {
				t.Fatalf("compliance %q: gate %q changed to %q/%q", compliance, g.Name, g.Status, g.Summary)
			}
		}
		if len(gotDiags) != 1 || gotDiags[0].Severity != "error" || gotDiags[0].Message != "boom" {
			t.Fatalf("compliance %q: diagnostics changed: %+v", compliance, gotDiags)
		}
	}
}

// TestApplyTierMatrixSkipReported checks step 5: a gate the matrix marks skip
// for a non-portable compliance is reported skipped with the reason, never run
// and never omitted. The cell is looked up dynamically because the matrix grows.
func TestApplyTierMatrixSkipReported(t *testing.T) {
	gate, compliance, cell := findCell(t, ModeSkip)
	control := ""
	for _, n := range AllGateNames() {
		if n != gate && Classify(n, compliance).Mode != ModeSkip {
			control = n
			break
		}
	}
	results := []diag.GateResult{{Name: gate, Status: diag.StatusPass, Summary: "ran anyway"}}
	diags := []diag.Diagnostic{{Gate: gate, Tool: "tool", RuleID: "T-SKIP", Severity: "error", Message: "should be dropped"}}
	if control != "" {
		results = append(results, diag.GateResult{Name: control, Status: diag.StatusPass, Summary: "kept"})
		diags = append(diags, diag.Diagnostic{Gate: control, Tool: "tool", RuleID: "T-KEEP", Severity: "error", Message: "kept"})
	}

	gotGates, gotDiags := applyTierMatrix(compliance, results, diags)

	var found *diag.GateResult
	for i := range gotGates {
		if gotGates[i].Name == gate {
			found = &gotGates[i]
		}
		if control != "" && gotGates[i].Name == control && gotGates[i].Summary != "kept" {
			t.Fatalf("control gate %q was modified: %+v", control, gotGates[i])
		}
	}
	if found == nil {
		t.Fatalf("skipped gate %q was omitted from the report", gate)
	}
	if found.Status != diag.StatusSkipped {
		t.Fatalf("gate %q status = %q, want %q", gate, found.Status, diag.StatusSkipped)
	}
	want := "skipped for " + compliance + ": "
	if !strings.HasPrefix(found.Summary, want) {
		t.Fatalf("gate %q summary = %q, want prefix %q", gate, found.Summary, want)
	}
	if r := strings.TrimSpace(cell.Reason); r != "" && !strings.Contains(found.Summary, r) {
		t.Fatalf("gate %q summary %q does not carry the matrix reason %q", gate, found.Summary, r)
	}
	for _, d := range gotDiags {
		if d.Gate == gate {
			t.Fatalf("skipped gate %q still carries diagnostic %q", gate, d.RuleID)
		}
	}
	if control != "" && len(gotDiags) != 1 {
		t.Fatalf("%d diagnostics kept, want 1 (the control gate's)", len(gotDiags))
	}
}

// TestApplyTierMatrixAdvisoryDowngraded checks that an advisory gate still runs,
// but its failure becomes a warning instead of a red report.
func TestApplyTierMatrixAdvisoryDowngraded(t *testing.T) {
	// No cell is advisory today, so the test makes one (it is not parallel, so
	// no other test reads the matrix meanwhile). Until CP 9.13c it skipped
	// itself in every run.
	const gate, compliance = "L4-musl", contract.ComplianceC17Strict
	row := Matrix[gate]
	seeded := maps.Clone(row)
	if seeded == nil {
		seeded = map[string]Cell{}
	}
	seeded[compliance] = Cell{Mode: ModeAdvisory, Reason: "seeded"}
	Matrix[gate] = seeded
	defer func() {
		if row == nil {
			delete(Matrix, gate)
		} else {
			Matrix[gate] = row
		}
	}()
	results := []diag.GateResult{testPass(gate)}
	results[0].Status, results[0].Summary = diag.StatusFail, "1 finding"
	if unread, _ := applyTierMatrix(compliance, []diag.GateResult{{Name: gate, Status: diag.StatusFail}}, nil); unread[0].Status != diag.StatusFail {
		t.Fatal("an advisory gate that did not look at everything passes")
	}
	diags := []diag.Diagnostic{{Gate: gate, Tool: "tool", RuleID: "T-ADV", Severity: "error", Message: "informational finding"}}

	gotGates, gotDiags := applyTierMatrix(compliance, results, diags)
	if len(gotGates) != 1 {
		t.Fatalf("%d gates, want 1", len(gotGates))
	}
	if gotGates[0].Status != diag.StatusPass {
		t.Fatalf("advisory gate %q status = %q, want %q", gate, gotGates[0].Status, diag.StatusPass)
	}
	if !strings.Contains(gotGates[0].Summary, "advisory for "+compliance) {
		t.Fatalf("advisory gate %q summary %q does not explain the downgrade", gate, gotGates[0].Summary)
	}
	if len(gotDiags) != 1 || gotDiags[0].Severity != "warning" {
		t.Fatalf("advisory diagnostics not downgraded to warning: %+v", gotDiags)
	}
	if hasErrorDiagnostic(gotDiags) {
		t.Fatal("downgraded advisory findings still fail the report")
	}
}

// findCell returns the first gate/compliance pair whose cell has mode, scanning
// every gate name against every non-portable compliance.
func findCell(t *testing.T, mode string) (gate, compliance string, cell Cell) {
	t.Helper()
	names := AllGateNames()
	if len(names) == 0 {
		t.Fatal("no gates registered")
	}
	for _, c := range contract.ComplianceNames {
		if c == contract.CompliancePortable {
			continue
		}
		for _, n := range names {
			if got := Classify(n, c); got.Mode == mode {
				return n, c, got
			}
		}
	}
	t.Fatalf("no gate is %q for any non-portable compliance", mode)
	return "", "", Cell{}
}
