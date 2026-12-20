package gates

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// llvmSymbolizer is the symbolizer from the pinned llvm-20 package (CP 2.1,
// Q26: no new package). The sanitizer runtimes call it in-process.
const llvmSymbolizer = "/usr/lib/llvm-20/bin/llvm-symbolizer"

// symbolizeOpts is appended to every <TOOL>_OPTIONS value.
const symbolizeOpts = ":symbolize=1:external_symbolizer_path=" + llvmSymbolizer

// symbolizerEnv names the symbolizer for every sanitizer runtime that reads
// a per-tool variable; harmless for the others.
var symbolizerEnv = []string{
	"LLVM_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"ASAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"MSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"TSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"UBSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
}

// withSymbolizer returns env with symbolization switched on: every
// *_OPTIONS entry gains symbolize=1 and the symbolizer path, and the
// per-tool path variables are added.
func withSymbolizer(env []string) []string {
	out := make([]string, 0, len(env)+len(symbolizerEnv))
	for _, e := range env {
		if k, _, ok := strings.Cut(e, "="); ok && strings.HasSuffix(k, "SAN_OPTIONS") {
			e += symbolizeOpts
		}
		out = append(out, e)
	}
	return append(out, symbolizerEnv...)
}

// sanitizerDiagnostic builds the failure diagnostic of a sanitizer run
// (CP 2.1, D4): the first in-slice frame becomes file/line/column, the other
// frames become related[], and the message is the report's first line. When
// no in-slice frame exists the location stays empty and the message keeps
// the truncated raw output, as before.
func sanitizerDiagnostic(gate, tool, rule, stdout, stderr string, exitCode int, tmpDir string, table ...*sites.Table) diag.Diagnostic {
	detail := strings.TrimSpace(stderr)
	if detail == "" {
		detail = strings.TrimSpace(stdout)
	}
	if detail == "" {
		detail = fmt.Sprintf("test binary exited with code %d", exitCode)
	}
	d := diag.Diagnostic{Gate: gate, Tool: tool, RuleID: rule, Severity: "error"}
	primary, rest := ParseSanitizerTrace(stdout+"\n"+stderr, tmpDir)
	d.Related = rest
	// CP 2.2: a host-side t_assert failure prints the guest marker; its
	// file:line is the fault, any parsed frames stay in related[].
	if f, l, expr, ok := ParseAssertMarker(stdout+"\n"+stderr, table...); ok {
		d.File, d.Line, d.Message = diag.CleanSlicePath(strings.TrimPrefix(f, tmpDir+"/")), l, assertMessage(expr)
		return d
	}
	if primary != nil {
		d.File, d.Line, d.Column = primary.File, primary.Line, primary.Column
		if h := sanitizerHeadline(stdout + "\n" + stderr); h != "" {
			d.Message = h
			return d
		}
	}
	if len(detail) > 2000 {
		detail = detail[:2000] + "\n... (truncated)"
	}
	d.Message = detail
	return d
}

// handleLeakRuleID is the rule a test program fails with when its t_os
// handles outlive it (CP 8.21a).
const handleLeakRuleID = "T-L4-HANDLE-LEAK"

// tOsLeakRe is the one line t_os_halt prints before it exits when it had to
// close t_os handles the test left open: "T_OS_LEAK:<n>", n >= 1. Text
// before the marker is tolerated (docs/runtime-markers.md, rule 1).
var tOsLeakRe = regexp.MustCompile(`T_OS_LEAK:([1-9][0-9]*)$`)

// osLeakCount returns the number of t_os handles t_os_halt had to close: the
// last line of output that ends in "T_OS_LEAK:<n>" once spaces and \r are
// trimmed (a serial line may end in \r). found is false when the run printed
// no such line.
func osLeakCount(output string) (n int, found bool) {
	for _, line := range strings.Split(output, "\n") {
		m := tOsLeakRe.FindStringSubmatch(strings.Trim(line, " \t\r"))
		if m == nil {
			continue
		}
		v, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		n, found = v, true
	}
	return n, found
}

// handleLeakDiagnostic judges one program's t_os_halt report against the
// open_at_halt its manifest declares. gate names the lane's gate, tool the
// lane's runner/emulator, program the program as the lane names it (its test
// file) and output the run's combined output. It returns nil when the count
// matches the declaration (or when there is neither a report nor a
// declaration) and one T-L4-HANDLE-LEAK diagnostic otherwise. Every lane that
// runs a test program calls this one function: the L4 sanitizer and dialect
// profiles, L4-coverage, L3-LEON3, the SPARC user lanes and the kernel lanes.
func handleLeakDiagnostic(gate, tool, program, output string, declared int) *diag.Diagnostic {
	n, found := osLeakCount(output)
	if found {
		if n == declared {
			return nil
		}
	} else if declared <= 0 {
		return nil
	}
	msg := fmt.Sprintf("%s declares open_at_halt %d but printed no T_OS_LEAK line: t_os_halt closed fewer t_os handles than declared", program, declared)
	if found {
		msg = fmt.Sprintf("%s ended with %d t_os handle(s) still open: t_os_halt closed them (T_OS_LEAK:%d); declared open_at_halt %d", program, n, n, declared)
	}
	return &diag.Diagnostic{
		Gate: gate, Tool: tool, RuleID: handleLeakRuleID, Severity: "error",
		File: program, Message: msg, FaultClass: diag.FaultTestFailure,
	}
}
