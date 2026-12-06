package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    v.Name(),
				Status:  diag.StatusSkipped,
				Summary: "CBMC C++17+ support pending CP 4.6c",
			},
		}
	}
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

	args := append(cbmcStdArgs(m),
		"-D__CPROVER__",
		"-I"+includeDir(),
		"-I"+sliceDir,
	)
	args = append(args, depIncludeArgs(m)...)
	args = append(args, u64OptIncludeArgs("analysis", m.EffectiveCompliance())...)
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

	var res cmdResult
	if syms := asmSymbols(sliceDir, m); len(syms) > 0 {
		// CP 3.4: CBMC cannot read assembly. Compile the C with goto-cc, give
		// each assembly symbol a havocing body (any return value, arbitrary
		// writes through its pointer arguments: a sound over-approximation),
		// then check the C as usual.
		var fail *gateOutput
		res, fail = runCBMCWithAsm(ctx, v.Name(), tmpDir, args, syms)
		if fail != nil {
			return *fail
		}
	} else {
		res = runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", args...)
	}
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

// runCBMCWithAsm runs the CBMC check through goto-cc and goto-instrument so the
// slice's assembly symbols get havocing bodies (CP 3.4). args is the direct
// cbmc argument list: front-end flags first, then check flags, then inputs.
func runCBMCWithAsm(ctx context.Context, gate, tmpDir string, args, syms []string) (cmdResult, *gateOutput) {
	var front, checks, inputs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--c89", a == "--c99", a == "--c11", a == "--c23":
			front = append(front, "-std="+strings.TrimPrefix(a, "--"))
		case a == "--gcc":
			// goto-cc is already a gcc driver; omit --gcc from cbmc check args.
		case strings.HasPrefix(a, "-D"), strings.HasPrefix(a, "-I"):
			front = append(front, a)
		case a == "--object-bits" || a == "--unwind":
			checks = append(checks, a, args[i+1])
			i++
		case strings.HasPrefix(a, "--"):
			checks = append(checks, a)
		default:
			inputs = append(inputs, a)
		}
	}
	setupFail := func(tool string, r cmdResult) *gateOutput {
		return &gateOutput{
			Gate: diag.GateResult{Name: gate, Status: diag.StatusFail, DurationMs: r.Duration.Milliseconds(), Summary: tool + " failed"},
			Diags: []diag.Diagnostic{{
				Gate: gate, Tool: tool, RuleID: "T-L5-SETUP",
				Severity: "error", Message: strings.TrimSpace(r.Stdout + "\n" + r.Stderr),
			}},
		}
	}
	gb := filepath.Join(tmpDir, "slice.gb")
	ccArgs := append(append(append([]string{}, front...), inputs...), "-o", gb)
	if r := runCmd(ctx, FormalTimeout, nil, tmpDir, "goto-cc", ccArgs...); r.ExitCode != 0 {
		return r, setupFail("goto-cc", r)
	}
	gbHavoc := filepath.Join(tmpDir, "slice-asm.gb")
	if r := runCmd(ctx, FormalTimeout, nil, tmpDir, "goto-instrument",
		"--generate-function-body", "^("+strings.Join(syms, "|")+")$",
		"--generate-function-body-options", "havoc,params:.*",
		gb, gbHavoc); r.ExitCode != 0 {
		return r, setupFail("goto-instrument", r)
	}
	return runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", append(checks, gbHavoc)...), nil
}
