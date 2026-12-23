package audit

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// Row 10 of docs/v0.4.0/research/guard-holes-2026-12-22.md (CP 9.13h): a gate
// whose tool failed is no evidence, whatever its rule is called.
func TestGCSToolFaultByClassIsNoEvidence(t *testing.T) {
	for _, class := range []string{diag.FaultInfrastructure, diag.FaultTimeout} {
		in := synthetic(t)
		in.Report.Gates[1].Status = diag.StatusFail // L1-tartarus-lint
		in.Report.Diagnostics = append(in.Report.Diagnostics, diag.Diagnostic{
			Gate: in.Report.Gates[1].Name, RuleID: "T-L4-SETUP", FaultClass: class, Severity: "error"})
		found := false
		for _, r := range Build(in).Rows {
			if r.ID != "Rule 17.2" {
				continue
			}
			found = true
			if r.Status == StatusCompliant {
				t.Errorf("%s: compliant on a gate whose tool failed", class)
			}
		}
		if !found {
			t.Fatal("no row for Rule 17.2")
		}
	}
}
