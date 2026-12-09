package diag

import "syscall"

// Fault classes (CP 3.6, D18): the closed set every diagnostic's fault_class
// takes a value from. Widening it needs schemas/report.v2.json (the
// fault_class enum) and the registry tests (TestRegistryFaultClasses, gates TestFaultClassDefaults) updated in
// the same change.
const (
	FaultCompile        = "compile"        // a compiler or linker rejected the build
	FaultStatic         = "static"         // a static-analysis or style finding
	FaultContract       = "contract"       // a manifest, lock, contract or policy violation
	FaultTestFailure    = "test_failure"   // a test ran and returned failure
	FaultAssert         = "assert"         // a guest t_assert fired (TARTARUS_ASSERT site= marker)
	FaultSanitizer      = "sanitizer"      // a sanitizer or runtime memory guard (the DOS canary) reported corruption
	FaultSignalSegv     = "signal_segv"    // killed by SIGSEGV
	FaultSignalBus      = "signal_bus"     // killed by SIGBUS
	FaultSignalIll      = "signal_ill"     // killed by SIGILL
	FaultSignalFpe      = "signal_fpe"     // killed by SIGFPE
	FaultSignalAbrt     = "signal_abrt"    // killed by SIGABRT
	FaultSignalOther    = "signal_other"   // killed by any other signal
	FaultTrap           = "trap"           // a guest hardware trap (T_LEON3_TRAP, T_DOS_FAULT)
	FaultTimeout        = "timeout"        // a run or proof hit its time limit
	FaultProofFailure   = "proof_failure"  // a formal proof failed (CBMC)
	FaultInfrastructure = "infrastructure" // the harness itself failed (docker, missing tool, I/O)
)

// FaultClasses is the closed set, in schema order.
var FaultClasses = []string{
	FaultCompile, FaultStatic, FaultContract, FaultTestFailure, FaultAssert,
	FaultSanitizer, FaultSignalSegv, FaultSignalBus, FaultSignalIll,
	FaultSignalFpe, FaultSignalAbrt, FaultSignalOther, FaultTrap,
	FaultTimeout, FaultProofFailure, FaultInfrastructure,
}

// ValidFaultClass reports whether c is in the closed set.
func ValidFaultClass(c string) bool {
	for _, k := range FaultClasses {
		if c == k {
			return true
		}
	}
	return false
}

// SignalFaultClass maps the signal that killed a process to its class. It
// takes the structured signal number, never message text.
func SignalFaultClass(sig int) string {
	switch syscall.Signal(sig) {
	case syscall.SIGSEGV:
		return FaultSignalSegv
	case syscall.SIGBUS:
		return FaultSignalBus
	case syscall.SIGILL:
		return FaultSignalIll
	case syscall.SIGFPE:
		return FaultSignalFpe
	case syscall.SIGABRT:
		return FaultSignalAbrt
	default:
		return FaultSignalOther
	}
}
