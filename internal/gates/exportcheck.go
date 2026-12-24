package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// ExportCheckPhase is the phase of a RunExportCheck report.
const ExportCheckPhase = "export-check"

// exportCheckUnits is how many slices are judged at once; their tools share
// the runner's CPU slots.
const exportCheckUnits = 4

// RunExportCheck checks what `tartarus export` wrote (CP 9.13f), staged in
// dir: Layer 1 on every slice the export carries, each with its own manifest,
// and the slice's tests, built from the exported files by a plain cc and run.
// load is the runner's slice loader.
func RunExportCheck(ctx context.Context, dir string, load func(sliceDir, depsDir string, deps []string) (*contract.Manifest, *diag.Report)) diag.Report {
	rep := diag.Report{Status: diag.StatusPass, Phase: ExportCheckPhase, Gates: []diag.GateResult{}, Diagnostics: []diag.Diagnostic{}}
	var plan exportcheck.Plan
	raw, err := os.ReadFile(filepath.Join(dir, exportcheck.PlanFile))
	if err == nil {
		err = json.Unmarshal(raw, &plan)
	}
	if err != nil || len(plan.Units)+len(plan.Programs) == 0 {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: ExportCheckPhase, Tool: "tartarus-runner", RuleID: "T-EXPORT-VERIFY", Severity: "error",
			Message: fmt.Sprintf("no readable check plan with at least one step: %v", err),
		})
		return rep
	}

	unitsDir := filepath.Join(dir, exportcheck.UnitsDir)
	lintCtx := withLoweredAsserts(ctx)
	reports := make([]diag.Report, len(plan.Units)+len(plan.Programs)+1)
	slots := make(chan struct{}, exportCheckUnits)
	var wg sync.WaitGroup
	start := func(i int, run func() diag.Report) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			reports[i] = run()
		}()
	}
	for i, u := range plan.Units {
		start(i, func() diag.Report {
			unitDir := filepath.Join(unitsDir, u.Name)
			m, failed := load(unitDir, unitsDir, u.Deps)
			if failed != nil {
				return *failed
			}
			return RunVerifyFast(lintCtx, unitDir, m, false)
		})
	}
	for i, p := range plan.Programs {
		start(len(plan.Units)+i, func() diag.Report { return runExportProgram(ctx, dir, p) })
	}
	if plan.Compile != nil {
		start(len(reports)-1, func() diag.Report {
			unitDir := filepath.Join(unitsDir, plan.Compile.Unit)
			m, err := contract.LoadManifest(unitDir)
			if err != nil {
				return diag.Report{Status: diag.StatusFail, Diagnostics: []diag.Diagnostic{exportFinding("export-compile", err.Error())}}
			}
			return compileExport(ctx, dir, m, *plan.Compile)
		})
	}
	wg.Wait()

	for i, r := range reports {
		gate := diag.GateResult{Name: "export-test", Status: r.Status}
		switch {
		case i < len(plan.Units):
			gate.Name, gate.Summary = "export-layer1", plan.Units[i].Name
		case i < len(reports)-1:
			gate.Summary = plan.Programs[i-len(plan.Units)].Name
		case plan.Compile == nil:
			continue
		default:
			lane, _ := compilerLane(plan.Compile.Lane)
			gate.Name, gate.Summary = exportcheck.CompileGate, lane.Toolchain
		}
		// A report that is not a pass without a finding would be a silent one.
		if r.Status != diag.StatusPass {
			rep.Status = diag.StatusFail
			if len(r.Diagnostics) == 0 {
				r.Diagnostics = []diag.Diagnostic{exportFinding(gate.Name, fmt.Sprintf("%s: status %q without a finding", gate.Summary, r.Status))}
			}
		}
		if r.Status == diag.StatusPass { // its own accounts, or the steps below, say so
			var ds []diag.Diagnostic
			gate, ds = Shown(diag.GateResult{Name: gate.Name, Summary: gate.Summary}, []string{gate.Summary}, []string{gate.Summary}, "")
			rep.Diagnostics = append(rep.Diagnostics, ds...)
		}
		rep.Gates = append(rep.Gates, gate)
		for _, d := range r.Diagnostics {
			if i < len(plan.Units) && d.File != "" {
				d.File = plan.Units[i].Name + "/" + strings.TrimPrefix(d.File, filepath.Join(unitsDir, plan.Units[i].Name)+"/")
			}
			rep.Diagnostics = append(rep.Diagnostics, d)
		}
	}
	return rep
}

func exportFinding(gate, msg string) diag.Diagnostic {
	return diag.Diagnostic{Gate: gate, Tool: "tartarus-runner", RuleID: "T-EXPORT-VERIFY", Severity: "error", Message: msg}
}

// compilerLane returns the lane whose compiler reads an export for lane name:
// its own, or a lane of the same family with the same sizes when its own
// cannot run here (a real-kernel lane; clang-cl without the Windows SDK).
func compilerLane(name string) (lanes.Lane, bool) {
	lane, ok := lanes.Get(name)
	runs := func(l lanes.Lane) bool {
		return l.Kernel == nil && (l.Name != lanes.LaneWinLLP64ClangCL || sdkPresent())
	}
	if !ok || runs(lane) {
		return lane, ok
	}
	for _, l := range lanes.All() {
		if runs(l) && l.AsmArch == lane.AsmArch && l.DataModel == lane.DataModel && l.OSBackend == lane.OSBackend {
			return l, true
		}
	}
	return lane, false
}

// compileExport reads the exported C with the compiler of the export's lane,
// which the host does not have. Only the export's own headers are there.
func compileExport(ctx context.Context, dir string, m *contract.Manifest, c exportcheck.Compile) diag.Report {
	lane, ok := compilerLane(c.Lane)
	if !ok {
		return diag.Report{Status: diag.StatusFail, Diagnostics: []diag.Diagnostic{exportFinding(exportcheck.CompileGate, "no compiler for lane "+c.Lane)}}
	}
	rep := diag.Report{Status: diag.StatusPass}
	inc := []string{"-I" + filepath.Join(dir, "export")}
	if err := refusesNonsense(ctx, lane, m); err != nil {
		return diag.Report{Status: diag.StatusFail, Diagnostics: []diag.Diagnostic{exportFinding(exportcheck.CompileGate, err.Error())}}
	}
	for _, f := range c.Files {
		cc, args := laneSyntaxCommand(filepath.Join(dir, f), lane, m, inc)
		tmp, err := os.MkdirTemp("", "export-compile-*")
		if err != nil {
			return diag.Report{Status: diag.StatusFail, Diagnostics: []diag.Diagnostic{exportFinding(exportcheck.CompileGate, err.Error())}}
		}
		res := runCmd(ctx, CompileTimeout, nil, tmp, cc, args...)
		os.RemoveAll(tmp)
		if res.ExitCode == 0 && !res.TimedOut {
			continue
		}
		rep.Status = diag.StatusFail
		d := exportFinding(exportcheck.CompileGate, "the compiler of lane "+c.Lane+" refuses the exported file: "+strings.TrimSpace(res.Stderr+"\n"+res.Stdout))
		d.Tool, d.File = cc, strings.TrimPrefix(f, "export/")
		rep.Diagnostics = append(rep.Diagnostics, d)
	}
	return rep
}

// refusesNonsense shows that a lane's compiler reads what it is given (CP
// 9.13i): not every one can list its files, but all refuse a text that is no C.
func refusesNonsense(ctx context.Context, lane lanes.Lane, m *contract.Manifest) error {
	tmp, err := os.MkdirTemp("", "export-compile-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	probe := filepath.Join(tmp, "nonsense.c")
	if err := os.WriteFile(probe, []byte("this is no C\n"), 0o600); err != nil {
		return err
	}
	cc, args := laneSyntaxCommand(probe, lane, m, nil)
	if res := runCmd(ctx, CompileTimeout, nil, tmp, cc, args...); res.broken() || res.ExitCode == 0 {
		return fmt.Errorf("%s %s on a file that is no C, so it cannot judge the export", cc, res.how())
	}
	return nil
}

// runExportProgram builds one test from the exported files and runs it.
func runExportProgram(ctx context.Context, dir string, p exportcheck.Program) diag.Report {
	fail := func(what string, res cmdResult) diag.Report {
		msg := what
		if out := strings.TrimSpace(res.Stderr + "\n" + res.Stdout); out != "" {
			msg += ": " + out
		}
		return diag.Report{Status: diag.StatusFail, Diagnostics: []diag.Diagnostic{{
			Gate: "export-test", Tool: "cc", RuleID: "T-EXPORT-VERIFY", Severity: "error", File: p.Name, Message: msg,
			Hint: "The slice's own test does not hold on the exported files; the build line is cc " + strings.Join(p.Args, " "),
		}}}
	}
	tmp, err := os.MkdirTemp("", "export-test-*")
	if err != nil {
		return fail("temporary directory: "+err.Error(), cmdResult{})
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "test")
	res := runCmd(ctx, CompileTimeout, nil, dir, "cc", append([]string{"-o", bin}, p.Args...)...)
	if res.ExitCode != 0 {
		return fail("the exported files do not build with a plain cc", res)
	}
	if res = runCmd(ctx, TestRunTimeout, nil, tmp, bin); res.ExitCode != p.Exit || res.TimedOut || res.Signaled {
		how := fmt.Sprintf("exit %d, want %d", res.ExitCode, p.Exit)
		if res.TimedOut {
			how = "timed out"
		} else if res.Signaled {
			how = res.SignalName
		}
		return fail("the test built from the exported files failed ("+how+")", res)
	}
	return diag.Report{Status: diag.StatusPass}
}
