package gates

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 7.13b: every gate that links and runs the slice's tests builds one
// binary per test program (contract.TestPrograms) and judges each run
// against the program's expected exit status. A slice with one program
// builds the same files under the same names and reports exactly what it
// reported before.

// testProgram is one test program as a gate sees it.
type testProgram struct {
	// label names the program in summaries, diagnostics and traces: the test
	// path when the slice has more than one test program, "" otherwise.
	label string
	// tests are the absolute paths of the tests linked into the program.
	tests []string
	// exit is the expected exit status; declared reports that test_exit
	// names the program (an unmet status is then T-TEST-EXIT).
	exit     int
	declared bool
	// openAtHalt is how many t_os handles the program declares it leaves open
	// at t_os_halt (open_at_halt, CP 8.21a); 0 declares a clean halt.
	openAtHalt int
}

// testPrograms returns the test programs the build for the lane called lane
// runs (the facts come from selectionLane, so a lane profile applies), in
// manifest order. Lane "" is the parse-only view: every test.
func testPrograms(sliceDir string, m *contract.Manifest, lane string) []testProgram {
	progs := m.TestPrograms(selectionLane(lane))
	labelled := m.PerProgramTests() && len(m.Tests) > 1
	out := make([]testProgram, 0, len(progs))
	for _, p := range progs {
		tp := testProgram{exit: p.Exit, declared: p.Declared, openAtHalt: p.OpenAtHalt}
		if labelled {
			tp.label = p.Name
		}
		for _, t := range p.Tests {
			tp.tests = append(tp.tests, filepath.Join(sliceDir, filepath.Clean(t)))
		}
		out = append(out, tp)
	}
	return out
}

// selectedTestPaths returns every test selected on lane, for the gates that
// compile each file on its own and link nothing (two mains never meet).
func selectedTestPaths(sliceDir string, m *contract.Manifest, lane string) []string {
	var out []string
	for _, p := range testPrograms(sliceDir, m, lane) {
		out = append(out, p.tests...)
	}
	return out
}

// progSuffix distinguishes program i's build products: "" for the first,
// so a slice with one program builds exactly the files it built before.
func progSuffix(i int) string {
	if i == 0 {
		return ""
	}
	return fmt.Sprintf("-p%d", i)
}

// progName is the program's name in merged output.
func progName(p testProgram, i int) string {
	if p.label != "" {
		return p.label
	}
	return fmt.Sprintf("test program %d", i+1)
}

// testExitMismatch reports whether a clean run (no signal, sanitizer report,
// assert marker or timeout: those keep the gate's own diagnostics) ended
// with a status other than the one the program's test_exit entry names.
func testExitMismatch(p testProgram, rc int) bool {
	return p.declared && rc != p.exit
}

// testExitDiagnostic is the T-TEST-EXIT diagnostic for a declared status
// that a clean run did not meet.
func testExitDiagnostic(gate, tool string, p testProgram, rc int, detail string) diag.Diagnostic {
	msg := fmt.Sprintf("Test program %s ended with status %d; test_exit expects %d.", testFileName(p), rc, p.exit)
	if detail = strings.TrimSpace(detail); detail != "" {
		if len(detail) > 1500 {
			detail = detail[len(detail)-1500:]
		}
		msg += " Output: " + detail
	}
	return diag.Diagnostic{
		Gate: gate, Tool: tool, RuleID: "T-TEST-EXIT", Severity: "error",
		File:       testFileName(p),
		Message:    msg,
		Hint:       "Make the program end with the status its test_exit entry names, or correct test_exit if the expectation is wrong.",
		FaultClass: diag.FaultTestFailure,
	}
}

// testFileName is the program's test file as the manifest lists it (its
// label) or, for an unlabelled program, the first test's base name.
func testFileName(p testProgram) string {
	if p.label != "" {
		return p.label
	}
	if len(p.tests) > 0 {
		return filepath.Base(p.tests[0])
	}
	return ""
}

// mergeProgramOutputs folds one gate's per-program results into one. The
// one result of a one-program slice is returned unchanged; a lone labelled
// program (one of several tests, the only one this lane selects) is named. With none (no test selected on the lane)
// the gate is skipped. Otherwise the gate fails if any program failed (its
// diagnostics are prefixed with the program's name, and the first failure
// gives the run class), is skipped only if every program was skipped, and
// passes otherwise; the first result's provenance and sizes are kept.
func mergeProgramOutputs(gate string, progs []testProgram, outs []gateOutput) gateOutput {
	if len(outs) == 1 {
		if progs[0].label == "" {
			return outs[0] // a one-program slice reports exactly as before
		}
		// One program of several runs on this lane: say which.
		o := outs[0]
		o.Diags = append([]diag.Diagnostic(nil), o.Diags...)
		for k := range o.Diags {
			o.Diags[k].Message = "[" + progs[0].label + "] " + o.Diags[k].Message
		}
		if o.Gate.Summary != "" {
			o.Gate.Summary = progs[0].label + ": " + o.Gate.Summary
		} else {
			o.Gate.Summary = progs[0].label
		}
		return o
	}
	if len(outs) == 0 {
		return gateOutput{Gate: diag.GateResult{Name: gate, Status: diag.StatusSkipped,
			Summary: "skipped (no test program selected on this lane)"}}
	}
	merged := gateOutput{Gate: outs[0].Gate}
	merged.Gate.DurationMs = 0
	var failed, passed, skipped []string
	for i, o := range outs {
		name := progName(progs[i], i)
		merged.Gate.DurationMs += o.Gate.DurationMs
		for _, d := range o.Diags {
			d.Message = "[" + name + "] " + d.Message
			merged.Diags = append(merged.Diags, d)
		}
		line := name
		if o.Gate.Summary != "" {
			line += ": " + o.Gate.Summary
		}
		switch o.Gate.Status {
		case diag.StatusFail:
			if merged.RunClass == "" {
				merged.RunClass = o.RunClass
			}
			failed = append(failed, line)
		case diag.StatusSkipped:
			skipped = append(skipped, line)
		default:
			passed = append(passed, line)
		}
	}
	switch {
	case len(failed) > 0:
		merged.Gate.Status = diag.StatusFail
		merged.Gate.Summary = fmt.Sprintf("%d of %d test programs failed: %s", len(failed), len(outs), strings.Join(failed, "; "))
	case len(passed) == 0:
		merged.Gate.Status = diag.StatusSkipped
		merged.Gate.Summary = strings.Join(skipped, "; ")
	default:
		merged.Gate.Status = diag.StatusPass
		merged.Gate.Summary = fmt.Sprintf("%d test programs: %s", len(outs), strings.Join(append(passed, skipped...), "; "))
	}
	return merged
}

// labelTraces sets the program label on each trace (diff-exec compares a
// program only with itself).
func labelTraces(p testProgram, trs ...TraceResult) []TraceResult {
	for i := range trs {
		trs[i].Program = p.label
	}
	return trs
}

// soleProgram is the one test program of a manifest that links every test
// together (the implementation-profile probe): its parse-only selection.
func soleProgram(sliceDir string, m *contract.Manifest) testProgram {
	progs := testPrograms(sliceDir, m, "")
	if len(progs) == 0 {
		return testProgram{}
	}
	return progs[0]
}
