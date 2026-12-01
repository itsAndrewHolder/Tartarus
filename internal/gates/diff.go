package gates

import (
	"fmt"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TraceResult holds deterministic Differential Execution output for one architecture gate.
type TraceResult struct {
	Gate      string
	Arch      string
	Skipped   bool
	Ran       bool
	ExitCode  int
	DiffLines []string
}

// ExtractDiffLines returns normalized T_DIFF:<tag>=<val> lines from stdout/serial output.
func ExtractDiffLines(output string) []string {
	norm := strings.ReplaceAll(output, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	lines := strings.Split(norm, "\n")
	out := make([]string, 0)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "T_DIFF:") {
			out = append(out, line)
		}
	}
	return out
}

// RunDiffExec compares deterministic outputs and exit codes across DOS, SPARC, and Linux.
func RunDiffExec(traces []TraceResult) gateOutput {
	var ref *TraceResult
	for i := range traces {
		if traces[i].Ran && traces[i].Gate == "L4-gcc-O2" {
			ref = &traces[i]
			break
		}
	}
	if ref == nil {
		for i := range traces {
			if traces[i].Ran && strings.HasPrefix(traces[i].Gate, "L4-") {
				ref = &traces[i]
				break
			}
		}
	}
	if ref == nil {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L4-diff-exec",
				Status:  diag.StatusSkipped,
				Summary: "skipped (no Linux reference execution completed)",
			},
		}
	}

	var diags []diag.Diagnostic
	compared := 0
	for _, tr := range traces {
		if !tr.Ran || tr.Gate == ref.Gate {
			continue
		}
		compared++
		if tr.ExitCode != ref.ExitCode {
			diags = append(diags, diag.Diagnostic{
				Gate:     "L4-diff-exec",
				Tool:     "tartarus-diff",
				RuleID:   "T-L4-DIFF-DIVERGENCE",
				Severity: "error",
				Message: fmt.Sprintf("Cross-architecture exit code divergence between %s (%d) and %s (%d).",
					ref.Arch, ref.ExitCode, tr.Arch, tr.ExitCode),
				Hint: "Inspect integer width, signedness, overflow, or endianness assumptions.",
			})
			continue
		}
		if !equalStringSlices(ref.DiffLines, tr.DiffLines) {
			diags = append(diags, diag.Diagnostic{
				Gate:     "L4-diff-exec",
				Tool:     "tartarus-diff",
				RuleID:   "T-L4-DIFF-DIVERGENCE",
				Severity: "error",
				Message: fmt.Sprintf("Cross-architecture T_DIFF trace divergence between %s %v and %s %v.",
					ref.Arch, ref.DiffLines, tr.Arch, tr.DiffLines),
				Hint: "Eliminate host-endian, word-size, or alignment-dependent behavior across DOS, SPARC, and Linux.",
			})
		}
	}

	if len(diags) > 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L4-diff-exec",
				Status:  diag.StatusFail,
				Summary: fmt.Sprintf("%d divergence(s) across %d arch(es)", len(diags), compared+1),
			},
			Diags: diags,
		}
	}
	if compared == 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L4-diff-exec",
				Status:  diag.StatusPass,
				Summary: fmt.Sprintf("linux trace (%d diff events)", len(ref.DiffLines)),
			},
		}
	}
	return gateOutput{
		Gate: diag.GateResult{
			Name:    "L4-diff-exec",
			Status:  diag.StatusPass,
			Summary: fmt.Sprintf("matched across %d arch targets (%d diff events)", compared+1, len(ref.DiffLines)),
		},
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
