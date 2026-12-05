package gates

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestC23ForwardGateRegistered (CP 2.15a): the gate can be rerun alone and
// its rule is registered.
func TestC23ForwardGateRegistered(t *testing.T) {
	if !IsVerifyGate("L1-c23-forward") {
		t.Fatal("L1-c23-forward is not in VerifyGateNames")
	}
	r, ok := diag.LookupRule("T-C23-FORWARD")
	if !ok || r.Layer != "L1" {
		t.Fatalf("T-C23-FORWARD not registered as an L1 rule: %+v", r)
	}
}
