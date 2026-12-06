package audit

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestC23AuditNoClaim(t *testing.T) {
	g := Build(Inputs{
		Slice:      "testdata/dialect_c23",
		Compliance: contract.ComplianceC23Strict,
	})
	if g.Claim != "none" {
		t.Fatalf("c23_strict GCS Claim = %q, want \"none\"", g.Claim)
	}
	if len(g.Rows) != 0 {
		t.Fatalf("c23_strict GCS Rows = %d, want 0", len(g.Rows))
	}
	if g.UBLedger != "" {
		t.Fatalf("c23_strict GCS UBLedger = %q, want empty", g.UBLedger)
	}
	for k, v := range g.Summary {
		if v != 0 {
			t.Errorf("c23_strict GCS Summary[%q] = %d, want 0", k, v)
		}
	}
}
