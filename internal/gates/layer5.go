package gates

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// FormalVerifier defines a pluggable Layer 5 formal verification engine
// (CBMC in v1; xr0-style memory and lifetime proofs in Phase 2 as a clean-room
// Tier 0 C89 reimplementation behind a Tartarus-owned front end, carrying no
// upstream xr0 code; GenMC stays dropped per Q26. See docs/v0.5.0/xr0-findings.md.)
type FormalVerifier interface {
	Name() string
	Verify(ctx context.Context, sliceDir string, m *contract.Manifest) gateOutput
}

// CBMCVerifier implements FormalVerifier using CBMC bounded model checking.
type CBMCVerifier struct{}

func (v *CBMCVerifier) Name() string { return "L5-cbmc" }

var cbmcPropFailRe = regexp.MustCompile(`^\s*\[([^\]]+)\]\s+line\s+(\d+)\s+(.+):\s+FAILURE\s*$`)

// Verify runs CBMC over slice sources and either formal_harnesses or non-concurrent test harnesses.
func (v *CBMCVerifier) Verify(ctx context.Context, sliceDir string, m *contract.Manifest) gateOutput {
	harnesses := sliceTestPaths(sliceDir, m)
	if len(m.FormalHarnesses) > 0 {
		harnesses = make([]string, 0, len(m.FormalHarnesses))
		for _, fh := range m.FormalHarnesses {
			harnesses = append(harnesses, sliceDir+"/"+fh)
		}
	} else if m.Env == "hosted" && m.Concurrency == "concurrent" {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    v.Name(),
				Status:  diag.StatusSkipped,
				Summary: "skipped (concurrent hosted slice without formal_harnesses)",
			},
		}
	}

	tmpDir, err := os.MkdirTemp("", "tartarus-l5-*")
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: v.Name(), Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: v.Name(), Tool: "cbmc", RuleID: "T-L5-SETUP",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	defer os.RemoveAll(tmpDir)

	args := []string{
		"--c89",
		"-D__CPROVER__",
		"-I" + includeDir(),
		"-I" + sliceDir,
	}
	args = append(args, depIncludeArgs(m)...)
	args = append(args,
		"--object-bits", "12",
		"--bounds-check",
		"--pointer-check",
		"--div-by-zero-check",
		"--signed-overflow-check",
		"--unsigned-overflow-check",
		"--pointer-overflow-check",
		"--unwind", fmt.Sprintf("%d", m.EffectiveCBMCUnwind()),
		"--unwinding-assertions",
	)
	args = append(args, sliceSourcePaths(sliceDir, m)...)
	args = append(args, harnesses...)
	args = append(args, depSourcePaths(m)...)
	args = append(args, rtMathSourcePath(m)...)
	args = append(args, runtimeSourcePath())

	res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", args...)
	durMs := res.Duration.Milliseconds()
	if res.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: v.Name(), Status: diag.StatusFail, DurationMs: durMs, Summary: "timeout"},
			Diags: []diag.Diagnostic{{
				Gate: v.Name(), Tool: "cbmc", RuleID: "T-L5-CBMC-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("CBMC verification timed out after %s.", FormalTimeout),
			}},
		}
	}

	combined := res.Stdout + "\n" + res.Stderr
	if res.ExitCode == 0 && strings.Contains(combined, "VERIFICATION SUCCESSFUL") {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       v.Name(),
				Status:     diag.StatusPass,
				DurationMs: durMs,
				Summary:    fmt.Sprintf("VERIFICATION SUCCESSFUL (unwind=%d)", m.EffectiveCBMCUnwind()),
			},
		}
	}

	var diags []diag.Diagnostic
	for _, raw := range strings.Split(combined, "\n") {
		if pm := cbmcPropFailRe.FindStringSubmatch(raw); pm != nil {
			diags = append(diags, diag.Diagnostic{
				Gate:     v.Name(),
				Tool:     "cbmc",
				RuleID:   "T-L5-CBMC",
				Severity: "error",
				Message:  fmt.Sprintf("Property %s failed at line %s: %s", pm[1], pm[2], strings.TrimSpace(pm[3])),
				Hint:     "Inspect invariants, array bounds, or arithmetic preconditions checked by CBMC.",
			})
		}
	}
	if len(diags) == 0 {
		detail := strings.TrimSpace(combined)
		if len(detail) > 2000 {
			detail = detail[len(detail)-2000:]
		}
		diags = []diag.Diagnostic{{
			Gate:     v.Name(),
			Tool:     "cbmc",
			RuleID:   "T-L5-CBMC",
			Severity: "error",
			Message:  detail,
		}}
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       v.Name(),
			Status:     diag.StatusFail,
			DurationMs: durMs,
			Summary:    "VERIFICATION FAILED",
		},
		Diags: diags,
	}
}

// RunLayer5 executes all configured formal verifiers for the slice.
func RunLayer5(ctx context.Context, sliceDir string, m *contract.Manifest) ([]diag.GateResult, []diag.Diagnostic) {
	if m.Triage == "foreign_quarantine" {
		return []diag.GateResult{{
			Name:    "L5-cbmc",
			Status:  diag.StatusSkipped,
			Summary: "skipped (foreign_quarantine thin shell)",
		}}, nil
	}
	verifiers := []FormalVerifier{&CBMCVerifier{}}
	gates := make([]diag.GateResult, 0, len(verifiers))
	var diags []diag.Diagnostic
	for _, vf := range verifiers {
		out := vf.Verify(ctx, sliceDir, m)
		gates = append(gates, out.Gate)
		diags = append(diags, out.Diags...)
	}
	return gates, diags
}
