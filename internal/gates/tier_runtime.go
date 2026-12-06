package gates

import (
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// runtimeWarningSeverity is the severity an advisory gate's findings are
// downgraded to (CP 3.2 step 5).
const runtimeWarningSeverity = "warning"

// applyTierMatrix applies the tier x gate matrix (CP 3.2) to the gate results
// and diagnostics a slice has already produced.
//
//   - A gate the matrix marks skip for this compliance is reported as
//     diag.StatusSkipped with "skipped for <compliance>: <reason>"; it is never
//     silently omitted, it never runs, and its findings are dropped.
//   - A gate the matrix marks advisory still runs; a failure is reported as a
//     pass with the reason appended and its findings become severity
//     "warning" so they cannot fail the report.
//   - A required gate is returned untouched.
//
// Portable slices ("" or "portable") are returned exactly as they came in, so
// today's behaviour is unchanged.
func applyTierMatrix(compliance string, results []diag.GateResult, diags []diag.Diagnostic) ([]diag.GateResult, []diag.Diagnostic) {
	if compliance == "" || compliance == contract.CompliancePortable {
		return results, diags
	}

	out := make([]diag.GateResult, 0, len(results))
	skipped := make(map[string]bool, len(results))
	advisory := make(map[string]bool, len(results))
	for _, g := range results {
		cell := Classify(g.Name, compliance)
		switch cell.Mode {
		case ModeSkip:
			reason := strings.TrimSpace(cell.Reason)
			if reason == "" {
				reason = "not applicable to this compliance tier"
			}
			skipped[g.Name] = true
			out = append(out, diag.GateResult{
				Name:    g.Name,
				Status:  diag.StatusSkipped,
				Summary: "skipped for " + compliance + ": " + reason,
			})
		case ModeAdvisory:
			advisory[g.Name] = true
			if g.Status == diag.StatusFail {
				g.Status = diag.StatusPass
				g.Summary = strings.TrimSpace(g.Summary + " (advisory for " + compliance + ": failure reported as warning)")
			}
			out = append(out, g)
		default:
			out = append(out, g)
		}
	}

	kept := make([]diag.Diagnostic, 0, len(diags))
	for _, d := range diags {
		if skipped[d.Gate] {
			continue
		}
		if advisory[d.Gate] && d.Severity != runtimeWarningSeverity {
			d.Severity = runtimeWarningSeverity
		}
		kept = append(kept, d)
	}
	return out, kept
}

// hasErrorDiagnostic reports whether any diagnostic may still fail a report.
// Warnings and information findings (including those downgraded from an
// advisory gate) do not.
func hasErrorDiagnostic(diags []diag.Diagnostic) bool {
	for _, d := range diags {
		switch d.Severity {
		case runtimeWarningSeverity, "information", "info":
		default:
			return true
		}
	}
	return false
}
