package gates

import (
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// runFaultClass (CP 3.6, D18) classifies a failed host process run from its
// structured result. Precedence: timeout, then the guest assert marker (the
// 3.5 assert trap ends in SIGILL after printing it, so the marker wins over
// the signal), then a sanitizer report, then the decoded signal. It returns
// "" when nothing specific is known, so the rule's default class applies.
func runFaultClass(res cmdResult, sanHit bool) string {
	switch {
	case res.TimedOut:
		return diag.FaultTimeout
	case hasAssertMarker(res):
		return diag.FaultAssert
	case sanHit:
		return diag.FaultSanitizer
	case res.Signaled:
		return diag.SignalFaultClass(res.Signal)
	}
	return ""
}

// buildFaultClass classes a failed build: a compiler stopped by its time
// limit rejected nothing (CP 8.30).
func buildFaultClass(res cmdResult) string {
	if res.TimedOut {
		return diag.FaultTimeout
	}
	return diag.FaultCompile
}

// buildDiags turns a failed build into findings: the compiler's own, or one
// under rule when it printed none or was stopped by its time limit.
func buildDiags(gate, tool, rule string, res cmdResult) []diag.Diagnostic {
	ds := diag.ParseCompilerDiagnostics(gate, tool, res.Stderr)
	if len(ds) > 0 && !res.TimedOut {
		return ds
	}
	d := diag.Diagnostic{
		Gate: gate, Tool: tool, RuleID: rule,
		Severity: "error", Message: strings.TrimSpace(res.Stderr),
	}
	if res.TimedOut {
		d.FaultClass = diag.FaultTimeout
	}
	return append(ds, d)
}

// hasAssertMarker reports whether the run printed a TARTARUS_ASSERT site= line.
func hasAssertMarker(res cmdResult) bool {
	_, _, _, ok := ParseAssertMarker(res.Stdout + "\n" + res.Stderr)
	return ok
}

// withFaultClass sets d's class when c is known and returns d.
func withFaultClass(d diag.Diagnostic, c string) diag.Diagnostic {
	if c != "" {
		d.FaultClass = c
	}
	return d
}

// emulatorFaultClass classes a full-system emulator run that ended without
// its exit marker. A signal there killed QEMU itself, not the guest, so it is
// a harness failure; otherwise the rule's default (a guest crash) applies.
func emulatorFaultClass(res cmdResult) string {
	if res.Signaled {
		return diag.FaultInfrastructure
	}
	return ""
}

// signalSuffix names the killing signal for a message, so exit code -1 is
// never the only evidence.
func signalSuffix(res cmdResult) string {
	if !res.Signaled {
		return ""
	}
	return ", killed by signal " + res.SignalName
}
