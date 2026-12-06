package diag

import (
	"strings"
	"testing"
)

// TestRegistryFaultClasses (CP 3.6): every registry rule, and every dynamic
// family LookupRule synthesises, carries a default class from the closed set.
func TestRegistryFaultClasses(t *testing.T) {
	rules := AllRules()
	if len(rules) == 0 {
		t.Fatal("empty registry")
	}
	for _, r := range rules {
		if !ValidFaultClass(r.FaultClass) {
			t.Errorf("%s: fault class %q is empty or outside the closed set", r.ID, r.FaultClass)
		}
	}
	for id, want := range map[string]string{
		"T-MISRA-10.4":              FaultStatic,
		"T-CPPCHECK-unreadVariable": FaultStatic,
		"T-CLANG-TIDY-bugprone-x":   FaultStatic,
		"T-GCC-WUNUSED":             FaultStatic,
		"T-CLANG-WSHADOW":           FaultStatic,
		"T-L4-GCC-O2-COMPILE":       FaultCompile,
		"T-L4-ASAN-UBSAN-COMPILE":   FaultCompile,
		"T-L2-DOS-ASSERT":           FaultAssert,
		"T-L3-SPARC-TRAP":           FaultTrap,
		"T-L5-CBMC":                 FaultProofFailure,
	} {
		doc, ok := LookupRule(id)
		if !ok {
			t.Errorf("%s: not resolved", id)
			continue
		}
		if doc.FaultClass != want {
			t.Errorf("%s: class %q, want %q", id, doc.FaultClass, want)
		}
	}
	// The schema enum and the Go set are the same closed set, in order.
	if got := strings.Join(FaultClasses, ","); got != "compile,static,contract,test_failure,assert,sanitizer,signal_segv,signal_bus,signal_ill,signal_fpe,signal_abrt,signal_other,trap,timeout,proof_failure,infrastructure" {
		t.Errorf("FaultClasses changed: %s", got)
	}
}

// TestSignalFaultClass maps the structured signal number, never text.
func TestSignalFaultClassMapping(t *testing.T) {
	for sig, want := range map[int]string{11: FaultSignalSegv, 7: FaultSignalBus, 4: FaultSignalIll, 8: FaultSignalFpe, 6: FaultSignalAbrt, 9: FaultSignalOther} {
		if got := SignalFaultClass(sig); got != want {
			t.Errorf("signal %d: %q, want %q", sig, got, want)
		}
	}
}
