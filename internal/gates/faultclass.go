package gates

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	tartarus "github.com/itsAndrewHolder/Tartarus"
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

// buildFaultClass classes a failed build. Only a compiler that ran to its end
// rejected something: one stopped by its time limit (CP 8.30), one that never
// started and one that was killed, itself or the pass it started, did not
// (CP 9.13h).
func buildFaultClass(res cmdResult) string {
	if res.broken() {
		return res.faultClass()
	}
	if strings.Contains(res.Stderr, "signal terminated program") { // the GCC driver, on its own pass
		return diag.FaultInfrastructure
	}
	return diag.FaultCompile
}

// buildDiags turns a failed build into findings: the compiler's own, or one
// under rule when it printed none or was stopped by its time limit.
func buildDiags(gate, tool, rule string, res cmdResult) []diag.Diagnostic {
	ds := diag.ParseCompilerDiagnostics(gate, tool, res.Stderr)
	class := buildFaultClass(res)
	if len(ds) > 0 && class == diag.FaultCompile {
		return ds
	}
	d := diag.Diagnostic{
		Gate: gate, Tool: tool, RuleID: rule,
		Severity: "error", Message: strings.TrimSpace(res.Stderr),
	}
	if class != diag.FaultCompile {
		d.FaultClass = class
		if d.Message == "" {
			d.Message = tool + " " + res.how()
		}
	}
	if name := bareRuntimeName(res.Stderr); name != "" {
		d.Hint = fmt.Sprintf("The linker looks for %s as a C++ function, but the Tartarus runtime is C. "+
			"Wrap the include: extern \"C\" { #include \"tartarus.h\" }, with each brace and the #include on a line of its own.", name)
	}
	return append(ds, d)
}

// cxxUndefinedRe matches GNU ld's report of an undefined C++ function with a
// t_ prefix and no namespace. ld prints the parameter types of a C++ name
// only; an undefined C function is a bare name.
var cxxUndefinedRe = regexp.MustCompile("undefined reference to [`'](t_[a-z0-9_]+)\\(")

// bareRuntimeName (CP 9.13f) returns the first runtime function a C++ file
// declared as C++, which happens when it includes tartarus.h outside
// extern "C", or "" when the link failed for another reason.
func bareRuntimeName(ldOutput string) string {
	for _, m := range cxxUndefinedRe.FindAllStringSubmatch(ldOutput, -1) {
		if runtimeFunctions()[m[1]] {
			return m[1]
		}
	}
	return ""
}

var runtimeProtoRe = regexp.MustCompile(`(?m)^[a-z][a-z0-9_ ]*[ *](t_[a-z0-9_]+)\(`)

// runtimeFunctions is the set of functions tartarus.h declares.
var runtimeFunctions = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, m := range runtimeProtoRe.FindAllStringSubmatch(tartarus.RuntimeH, -1) {
		out[m[1]] = true
	}
	return out
})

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
