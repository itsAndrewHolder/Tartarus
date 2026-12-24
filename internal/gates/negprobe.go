package gates

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// NegProbeGate is the gate that runs a slice's negative probes (CP 3.7, D18).
const NegProbeGate = "L4-negprobe"

// runNegativeProbes builds each probe file with the slice sources (never the
// slice's tests) in the named gate's profile, runs it, and requires the run to
// fail with the probe's expected fault class. A probe that passes means the
// gate is blind (T-L4-NEGPROBE-PASSED); one that fails with another class is
// T-L4-NEGPROBE-WRONG-CLASS. probeInputs are the C inputs without tests.
func runNegativeProbes(ctx context.Context, sliceDir, tmpDir string, incArgs, probeInputs []string, profiles []buildProfile, m *contract.Manifest) gateOutput {
	byGate := make(map[string]buildProfile, len(profiles))
	for _, p := range profiles {
		byGate[p.Gate] = p
	}
	compliance := m.EffectiveCompliance()
	gr := diag.GateResult{Name: NegProbeGate, Status: statusRan}
	var seen []string
	var ds []diag.Diagnostic
	caught, failed, skipped, advisory := 0, 0, 0, 0
	for _, np := range m.NegativeProbes {
		run := diag.NegativeProbeRun{
			NegativeProbe: np.ID, File: np.File, Gate: np.Gate, ExpectFaultClass: np.ExpectFaultClass,
		}
		prof, ok := byGate[np.Gate]
		cell := Classify(np.Gate, compliance)
		if !ok || cell.Mode == ModeSkip {
			// A probe that cannot run proves nothing, so it fails verify
			// instead of passing quietly (CP 3.7 review).
			why := "the gate is not built for this slice (no x86_64 variant of its assembly)"
			if ok {
				why = "the tier matrix skips it for " + compliance
				if r := strings.TrimSpace(cell.Reason); r != "" {
					why += " (" + r + ")"
				}
			}
			run.Outcome = diag.ProbeSkipped
			gr.NegativeProbes = append(gr.NegativeProbes, run)
			ds = append(ds, diag.Diagnostic{
				Gate: NegProbeGate, Tool: "tartarus", RuleID: "T-L4-NEGPROBE-SKIPPED", Severity: "error",
				File: np.File, FaultClass: diag.FaultContract,
				Message: fmt.Sprintf("Negative probe %q names %s, which does not run here: %s. Move the probe to a gate that runs for this slice.", np.ID, np.Gate, why),
			})
			skipped++
			failed++
			continue
		}
		prof.RecordTrace = false
		prof.Probe = true
		prof.Sizes = nil // the budget caps the slice's program, never a faulty one (CP 9.13c)
		dir, err := os.MkdirTemp(tmpDir, "negprobe-*")
		if err != nil {
			run.Outcome = diag.ProbeSkipped
			gr.NegativeProbes = append(gr.NegativeProbes, run)
			ds = append(ds, diag.Diagnostic{
				Gate: NegProbeGate, Tool: "tartarus", RuleID: "T-L4-SETUP", Severity: "error",
				Message: err.Error(), FaultClass: diag.FaultInfrastructure,
			})
			failed++
			continue
		}
		inputs := append(append([]string{}, probeInputs...), filepath.Join(sliceDir, filepath.Clean(np.File)))
		out, _ := runProfile(ctx, sliceDir, dir, incArgs, inputs, prof)
		gr.DurationMs += out.Gate.DurationMs
		run.FaultClass = out.RunClass

		var d diag.Diagnostic
		switch {
		case out.Gate.Status == statusRan:
			run.Outcome = diag.ProbeBlind
			d = diag.Diagnostic{
				RuleID: "T-L4-NEGPROBE-PASSED",
				Message: fmt.Sprintf("Negative probe %q passed on %s: the gate did not catch the fault it must reject as %s, so it is blind for this slice.",
					np.ID, np.Gate, np.ExpectFaultClass),
			}
		case out.RunClass != np.ExpectFaultClass:
			run.Outcome = diag.ProbeWrongClass
			d = diag.Diagnostic{
				RuleID: "T-L4-NEGPROBE-WRONG-CLASS",
				Message: fmt.Sprintf("Negative probe %q failed on %s with fault_class %s; it must fail with %s.%s",
					np.ID, np.Gate, out.RunClass, np.ExpectFaultClass, firstMessage(out.Diags)),
			}
		default:
			run.Outcome = diag.ProbeCaught
			seen = append(seen, "probe "+np.ID)
			caught++
		}
		gr.NegativeProbes = append(gr.NegativeProbes, run)
		if d.RuleID == "" {
			continue
		}
		d.Gate, d.Tool, d.File, d.Severity = NegProbeGate, "tartarus", np.File, "error"
		d.FaultClass = diag.FaultContract
		if cell.Mode == ModeAdvisory {
			// The named gate only warns at this tier, so its probe does too.
			d.Severity = runtimeWarningSeverity
			advisory++
		} else {
			failed++
		}
		ds = append(ds, d)
	}
	if failed > 0 {
		gr.Status = diag.StatusFail
	}
	gr.Summary = fmt.Sprintf("%d of %d negative probe(s) caught", caught, len(m.NegativeProbes))
	if skipped > 0 {
		gr.Summary += fmt.Sprintf(", %d could not run", skipped)
	}
	if advisory > 0 {
		gr.Summary += fmt.Sprintf(" (%d failure(s) on gates advisory for %s, reported as warnings)", advisory, compliance)
	}
	return gateOutput{Gate: gr, Diags: ds, seen: seen}
}

// withProbeExit tells the sanitizers of a probe's run to end it with an exit
// code that follows from the linked program, which cannot know it. The stored
// run of the same program has the same code.
func withProbeExit(env []string, bin string) ([]string, int) {
	raw, _ := os.ReadFile(bin) // a program that is not there does not run either
	sum := sha256.Sum256(raw)
	code := 80 + int(sum[0])%40
	out := make([]string, 0, len(env))
	for _, e := range env {
		if k, _, ok := strings.Cut(e, "="); ok && strings.HasSuffix(k, "SAN_OPTIONS") {
			e += fmt.Sprintf(":exitcode=%d", code)
		}
		out = append(out, e)
	}
	return out, code
}

// firstMessage returns " Gate output: <first line>" for context, or "".
func firstMessage(ds []diag.Diagnostic) string {
	for _, d := range ds {
		if msg := strings.TrimSpace(d.Message); msg != "" {
			if i := strings.IndexByte(msg, '\n'); i >= 0 {
				msg = msg[:i]
			}
			return " Gate output: " + msg
		}
	}
	return ""
}
