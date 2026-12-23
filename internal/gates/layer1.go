package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/docs/impl"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

type gateOutput struct {
	Gate  diag.GateResult
	Diags []diag.Diagnostic
	// RunClass (CP 3.7) is the fault class the run itself decoded, never a
	// rule default: "" for a pass. Negative probes compare it with the class
	// they expect.
	RunClass string
	// LockOrder (CP 9.2) holds the merged cross-TU lock graph from L1-tartarus-lint.
	LockOrder *diag.LockOrderReport
	// Stack (CP 9.10) holds the merged cross-TU cumulative stack graph from L1-tartarus-lint.
	Stack *diag.StackReport
}

// RunLayer1 runs all 7 static C89 / MISRA / JPL / JSF-AV / custom AST checks in parallel,
// or mechanically verifies foreign_quarantine thin shells.
func RunLayer1(ctx context.Context, sliceDir string, m *contract.Manifest) ([]diag.GateResult, []diag.Diagnostic) {
	gs, ds, _, _ := runLayer1WithReports(ctx, sliceDir, m, nil)
	return gs, ds
}

// layer1Check is one Layer 1 gate: every finding run returns carries the
// gate's own name.
type layer1Check struct {
	gate string
	run  func() gateOutput
}

// runLayer1Checks runs the checks want names, side by side, in list order.
func runLayer1Checks(checks []layer1Check, want gateFilter) []gateOutput {
	checks = slices.DeleteFunc(checks, func(c layer1Check) bool { return !want.wants(c.gate) })
	outputs := make([]gateOutput, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outputs[i] = c.run()
		}()
	}
	wg.Wait()
	return outputs
}

// layer1Input is what both halves of Layer 1 read. Its gates run in two
// invocations (CP 9.13e): "layer1-tools" holds the compilers and analyzers of
// others, "layer1" what reads tartarus-lint, a rule or the slice's own text. A
// change to our own lint then leaves the first half's results reused.
type layer1Input struct {
	sliceDir            string
	m                   *contract.Manifest
	srcs, allC, incArgs []string
	resDir              string
}

func newLayer1Input(ctx context.Context, sliceDir string, m *contract.Manifest) layer1Input {
	in := layer1Input{sliceDir: sliceDir, m: m, resDir: clangResourceDir(ctx)}
	in.srcs = sliceSourcePaths(sliceDir, m, "") // -fsyntax-only and parse-only tools see every backend
	in.allC = append(append([]string{}, in.srcs...), sliceTestPaths(sliceDir, m)...)
	if m.Triage == "foreign_quarantine" {
		in.incArgs = cIncludeRuntimeArgsForLane(sliceDir, m, "analysis")
		return in
	}
	// CP 7.19: the L4-spill files are checked as test code, with the
	// include path of the spill program (its spill deps included).
	for _, f := range m.SpillLintFiles() {
		in.allC = append(in.allC, filepath.Join(sliceDir, filepath.Clean(f)))
	}
	// CP 9.5: formal_models are Tier 0 C89 sequential reference models for
	// isolated assembly slices; lint them alongside the slice's C files.
	for _, f := range m.FormalModels {
		in.allC = append(in.allC, filepath.Join(sliceDir, filepath.Clean(f)))
	}
	in.incArgs = cIncludeRuntimeArgsForLane(sliceDir, contract.SpillManifest(m), "analysis")
	return in
}

// layer1ToolChecks are the gates of the "layer1-tools" invocation. None of them
// may run tartarus-lint: its domain has no such file.
func layer1ToolChecks(ctx context.Context, in layer1Input) []layer1Check {
	sliceDir, m, srcs, allC, incArgs := in.sliceDir, in.m, in.srcs, in.allC, in.incArgs
	if m.Triage == "foreign_quarantine" {
		return quarantineToolChecks(ctx, in)
	}
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	return []layer1Check{
		{"L1-gcc", func() gateOutput { return runL1GCC(ctx, sliceDir, m, incArgs, allC) }},
		{"L1-clang", func() gateOutput { return runL1Clang(ctx, sliceDir, m, incArgs, allC) }},
		{"L1-clang-tidy", func() gateOutput { return runL1ClangTidy(ctx, sliceDir, m, incArgs, in.resDir, srcs) }},
		{"L1-cppcheck-misra", func() gateOutput {
			if isCxx || Classify("L1-cppcheck-misra", m.EffectiveCompliance()).Mode == ModeSkip {
				return gateOutput{Gate: diag.GateResult{
					Name:    "L1-cppcheck-misra",
					Status:  diag.StatusSkipped,
					Summary: Classify("L1-cppcheck-misra", m.EffectiveCompliance()).Reason,
				}}
			}
			return runL1Cppcheck(ctx, sliceDir, m, srcs)
		}},
		{"L1-c23-forward", func() gateOutput {
			if isCxx {
				return gateOutput{Gate: diag.GateResult{
					Name:    "L1-c23-forward",
					Status:  diag.StatusSkipped,
					Summary: Classify("L1-c23-forward", m.EffectiveCompliance()).Reason,
				}}
			}
			return runL1C23Forward(ctx, sliceDir, incArgs, allC)
		}},
	}
}

// layer1LintChecks are the gates of the "layer1" invocation.
func layer1LintChecks(ctx context.Context, in layer1Input, assertFixes bool) []layer1Check {
	sliceDir, m, allC := in.sliceDir, in.m, in.allC
	if m.Triage == "foreign_quarantine" {
		return quarantineLintChecks(ctx, in)
	}
	return []layer1Check{
		{"L1-tartarus-lint", func() gateOutput {
			return runL1TartarusLint(ctx, sliceDir, m, in.incArgs, in.resDir, allC, assertFixes)
		}},
		{"L1-no-suppress", func() gateOutput { return runL1NoSuppress(sliceDir, m) }},
		{asmGate, func() gateOutput { return runL1AsmIsolation(ctx, sliceDir, m) }},
		{StampJustifiedGate, func() gateOutput {
			stamped := append([]string{filepath.Join(sliceDir, filepath.Clean(m.Header))}, allC...)
			for _, gh := range m.GeneratedHeaders() {
				stamped = append(stamped, filepath.Join(sliceDir, filepath.Clean(gh)))
			}
			for _, f := range m.SpillFiles() {
				if contract.IsGeneratedHeaderExt(f) {
					stamped = append(stamped, filepath.Join(sliceDir, filepath.Clean(f)))
				}
			}
			return runL1StampJustified(ctx, sliceDir, m, stamped)
		}},
	}
}

// runLayer1Tools and runLayer1Lint each run one half of Layer 1, as its own
// invocation; runLayer1WithReports runs both.
func runLayer1Tools(ctx context.Context, sliceDir string, m *contract.Manifest) VerifyInvocation {
	return layer1Outcome(runLayer1Checks(layer1ToolChecks(ctx, newLayer1Input(ctx, sliceDir, m)), nil))
}

func runLayer1Lint(ctx context.Context, sliceDir string, m *contract.Manifest, assertFixes bool) VerifyInvocation {
	return layer1Outcome(runLayer1Checks(layer1LintChecks(ctx, newLayer1Input(ctx, sliceDir, m), assertFixes), nil))
}

func runLayer1WithReports(ctx context.Context, sliceDir string, m *contract.Manifest, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, *diag.LockOrderReport, *diag.StackReport) {
	in := newLayer1Input(ctx, sliceDir, m)
	v := layer1Outcome(runLayer1Checks(append(layer1ToolChecks(ctx, in), layer1LintChecks(ctx, in, false)...), want))
	return v.Gates, v.Diags, v.LockOrder, v.Stack
}

func layer1Outcome(outputs []gateOutput) VerifyInvocation {
	v := VerifyInvocation{Gates: make([]diag.GateResult, 0, len(outputs))}
	for _, o := range outputs {
		v.Gates = append(v.Gates, o.Gate)
		v.Diags = append(v.Diags, o.Diags...)
		if o.LockOrder != nil {
			v.LockOrder = o.LockOrder
		}
		if o.Stack != nil {
			v.Stack = o.Stack
		}
	}
	return v
}

func runL1GCC(ctx context.Context, sliceDir string, m *contract.Manifest, incArgs, files []string) gateOutput {
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	driver := driverForCompliance("gcc", m.EffectiveCompliance())
	var args []string
	if isCxx {
		args = append(cStdArgs(m),
			"-Wall", "-Wextra", "-Werror",
			"-Wconversion", "-Wsign-conversion", "-Wshadow",
			"-Wnon-virtual-dtor", "-Woverloaded-virtual",
			"-Wdouble-promotion", "-Wformat=2", "-Wundef",
			"-Wcast-qual", "-Wcast-align", "-Wwrite-strings", "-Wvla",
			"-fsyntax-only",
		)
	} else {
		args = append(cStdArgs(m),
			"-Wall", "-Wextra", "-Werror",
			"-Wconversion", "-Wsign-conversion", "-Wshadow",
			"-Wstrict-prototypes", "-Wmissing-prototypes", "-Wold-style-definition",
			"-Wdouble-promotion", "-Wformat=2", "-Wundef",
			"-Wcast-qual", "-Wcast-align", "-Wwrite-strings", "-Wvla",
			"-fanalyzer", "-fsyntax-only",
		)
	}
	if isKernelProfile(m) {
		args = append(args, "-ffreestanding", "-fno-builtin", "-mgeneral-regs-only")
	}
	args = append(args, incArgs...)
	args = append(args, files...)

	res := runCmd(ctx, CompileTimeout, nil, sliceDir, driver, args...)
	summary := stdFlagLabel(m)
	if isCxx {
		summary = driver + " " + summary
	}
	g := diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds(), Summary: summary}
	if res.ExitCode == 0 {
		return gateOutput{Gate: g}
	}
	g.Status = diag.StatusFail
	ds := diag.ParseCompilerDiagnostics("L1-gcc", driver, res.Stderr)
	if len(ds) == 0 {
		ds = []diag.Diagnostic{{
			Gate: "L1-gcc", Tool: driver, RuleID: "T-GCC-ERROR",
			Severity: "error", Message: strings.TrimSpace(res.Stderr),
		}}
	}
	return gateOutput{Gate: g, Diags: ds}
}

// c23Std is the C23 spelling: GCC 14+ accepts -std=c23; older GCC only
// knows -std=c2x. Probed once per process.
var (
	c23StdOnce sync.Once
	c23StdFlag = "-std=c23"
)

func c23Std(ctx context.Context) string {
	c23StdOnce.Do(func() {
		res := runCmd(ctx, CompileTimeout, nil, ".", "gcc", "-dumpversion")
		major := 0
		fmt.Sscanf(strings.TrimSpace(res.Stdout), "%d", &major)
		if res.ExitCode == 0 && major > 0 && major < 14 {
			c23StdFlag = "-std=c2x"
		}
	})
	return c23StdFlag
}

// runL1C23Forward (CP 2.15a) checks that Tier 0 C89 source also compiles as
// C23, so it never uses a name C23 made a keyword or a construct C23 removed.
// Every failure is T-C23-FORWARD, so the GCS credits this gate, not L1-gcc.
func runL1C23Forward(ctx context.Context, sliceDir string, incArgs, files []string) gateOutput {
	std := c23Std(ctx)
	args := []string{
		std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
		"-fsyntax-only",
	}
	args = append(args, incArgs...)
	args = append(args, files...)

	res := runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", args...)
	g := diag.GateResult{Name: "L1-c23-forward", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds(), Summary: "gcc " + std}
	if res.ExitCode == 0 {
		return gateOutput{Gate: g}
	}
	g.Status = diag.StatusFail
	ds := diag.ParseCompilerDiagnostics("L1-c23-forward", "gcc", res.Stderr)
	if len(ds) == 0 {
		ds = []diag.Diagnostic{{Gate: "L1-c23-forward", Tool: "gcc", Severity: "error", Message: strings.TrimSpace(res.Stderr)}}
	}
	for i := range ds {
		ds[i].RuleID = "T-C23-FORWARD"
	}
	return gateOutput{Gate: g, Diags: ds}
}

func runL1Clang(ctx context.Context, sliceDir string, m *contract.Manifest, incArgs, files []string) gateOutput {
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	driver := driverForCompliance("clang", m.EffectiveCompliance())
	stdFlag, _ := contract.StdFlag(m)
	args := append(cStdArgs(m), "-Wall", "-Wextra", "-Werror")
	if isCxx {
		args = append(args,
			"-Wswitch-enum", "-Wunreachable-code",
			"-Wimplicit-fallthrough", "-Wconversion", "-Wsign-conversion", "-Wshadow",
			"-Wnon-virtual-dtor", "-Woverloaded-virtual",
			"-Wdouble-promotion", "-Wformat=2", "-Wundef",
			"-Wcast-qual", "-Wcast-align", "-Wwrite-strings", "-Wvla",
			"-fsyntax-only",
		)
	} else {
		if stdFlag == "-std=c89" {
			args = append(args, "-Wdeclaration-after-statement")
		}
		args = append(args,
			"-Wswitch-enum", "-Wunreachable-code",
			"-Wimplicit-fallthrough", "-Wconversion", "-Wsign-conversion", "-Wshadow",
			"-Wstrict-prototypes", "-Wmissing-prototypes", "-Wold-style-definition",
			"-Wdouble-promotion", "-Wformat=2", "-Wundef",
			"-Wcast-qual", "-Wcast-align", "-Wwrite-strings", "-Wvla",
			"-fsyntax-only",
		)
	}
	if isKernelProfile(m) {
		args = append(args, "-ffreestanding", "-fno-builtin", "-mgeneral-regs-only")
	}
	args = append(args, incArgs...)
	args = append(args, files...)

	res := runCmd(ctx, CompileTimeout, nil, sliceDir, driver, args...)
	summary := stdFlagLabel(m)
	if isCxx {
		summary = driver + " " + summary
	}
	g := diag.GateResult{Name: "L1-clang", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds(), Summary: summary}
	if res.ExitCode == 0 {
		return gateOutput{Gate: g}
	}
	g.Status = diag.StatusFail
	toolName := "clang"
	if isCxx {
		toolName = "clang++"
	}
	ds := diag.ParseCompilerDiagnostics("L1-clang", toolName, res.Stderr)
	if len(ds) == 0 {
		ds = []diag.Diagnostic{{
			Gate: "L1-clang", Tool: toolName, RuleID: "T-CLANG-ERROR",
			Severity: "error", Message: strings.TrimSpace(res.Stderr),
		}}
	}
	return gateOutput{Gate: g, Diags: ds}
}

func runL1ClangTidy(ctx context.Context, sliceDir string, m *contract.Manifest, incArgs []string, resDir string, files []string) gateOutput {
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	var args []string
	if isCxx {
		args = []string{
			"--checks=-*,bugprone-*,clang-analyzer-*,misc-*,modernize-use-nullptr,modernize-use-override,performance-*,-bugprone-easily-swappable-parameters,-misc-non-private-member-variables-in-classes,-misc-include-cleaner",
			"--quiet",
		}
	} else {
		args = []string{
			"--config-file=" + tidyConfigPath(),
			"--quiet",
			// The config names /workspace/src; an exported slice is elsewhere.
			"--header-filter=^(/workspace/src|" + regexp.QuoteMeta(sliceDir) + ")/.*",
		}
	}
	args = append(args, files...)
	args = append(args, "--")
	args = append(args, cStdArgs(m)...)
	if resDir != "" {
		args = append(args, "-resource-dir="+resDir)
	}
	args = append(args, incArgs...)
	if !isCxx && assertsLowered(ctx) {
		facts, err := writeRuntimeFacts("tartarus_facts.h", clangFacts)
		if err != nil {
			return gateOutput{
				Gate: diag.GateResult{Name: "L1-clang-tidy", Status: diag.StatusFail, Summary: err.Error()},
				Diags: []diag.Diagnostic{{
					Gate: "L1-clang-tidy", Tool: "clang-tidy", RuleID: "T-CLANG-TIDY",
					Severity: "error", Message: err.Error(),
				}},
			}
		}
		defer os.RemoveAll(filepath.Dir(facts))
		args = append(args, "-include", facts)
	}

	res := runCmd(ctx, AnalyzerTimeout, nil, sliceDir, "clang-tidy-20", args...)
	g := diag.GateResult{Name: "L1-clang-tidy", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds()}
	if res.TimedOut {
		g.Status = diag.StatusFail
		g.Summary = "timeout"
		return gateOutput{
			Gate: g,
			Diags: []diag.Diagnostic{{
				Gate: "L1-clang-tidy", Tool: "clang-tidy", RuleID: "T-CLANG-TIDY",
				Severity: "error", Message: fmt.Sprintf("clang-tidy timed out after %s", AnalyzerTimeout),
			}},
		}
	}
	if isCxx {
		g.Summary = "clang-tidy-20 " + stdFlagLabel(m)
	}
	combined := res.Stdout + "\n" + res.Stderr
	ds := diag.ParseCompilerDiagnostics("L1-clang-tidy", "clang-tidy", combined)
	if res.ExitCode == 0 && len(ds) == 0 {
		return gateOutput{Gate: g}
	}
	g.Status = diag.StatusFail
	if len(ds) == 0 {
		msg := strings.TrimSpace(combined)
		if msg == "" {
			msg = "clang-tidy exited non-zero"
		}
		ds = []diag.Diagnostic{{
			Gate: "L1-clang-tidy", Tool: "clang-tidy", RuleID: "T-CLANG-TIDY",
			Severity: "error", Message: msg,
		}}
	}
	return gateOutput{Gate: g, Diags: ds}
}

// runL1Cppcheck runs Cppcheck and its MISRA addon on files. A slice with
// backend sources (CP 6.5 source_when) is checked once per backend variant:
// the addon's whole-program rules (8.6: one external definition) must see
// one backend at a time, as every build does. Diagnostics are merged.
func runL1Cppcheck(ctx context.Context, sliceDir string, m *contract.Manifest, files []string) gateOutput {
	variants := backendVariants(m)
	if len(variants) == 1 && variants[0].label == "" {
		return runL1CppcheckOnce(ctx, sliceDir, m, files)
	}
	merged := gateOutput{Gate: diag.GateResult{Name: "L1-cppcheck-misra", Status: diag.StatusPass}}
	seen := map[string]bool{}
	labels := make([]string, 0, len(variants))
	for _, variant := range variants {
		labels = append(labels, variant.label)
		out := runL1CppcheckOnce(ctx, sliceDir, m, sliceSourcePaths(sliceDir, m, variant.lane))
		merged.Gate.DurationMs += out.Gate.DurationMs
		if out.Gate.Status == diag.StatusFail {
			merged.Gate.Status = diag.StatusFail
			if merged.Gate.Summary == "" {
				merged.Gate.Summary = out.Gate.Summary
			}
		}
		for _, d := range out.Diags {
			key := fmt.Sprintf("%s|%s|%d|%s", d.RuleID, d.File, d.Line, d.Message)
			if !seen[key] {
				seen[key] = true
				merged.Diags = append(merged.Diags, d)
			}
		}
	}
	if merged.Gate.Status == diag.StatusPass {
		merged.Gate.Summary = fmt.Sprintf("%d backends [%s]", len(variants), strings.Join(labels, ", "))
	}
	return merged
}

// loweredKey marks a context that judges exported text (CP 9.13f).
type loweredKey struct{}

// withLoweredAsserts says that the C under check has t_assert(c) written as
// `if (!(c)) { t_assert_fail(...); }` (CP 5.7), as an export does.
func withLoweredAsserts(ctx context.Context) context.Context {
	return context.WithValue(ctx, loweredKey{}, true)
}

func assertsLowered(ctx context.Context) bool {
	lowered, _ := ctx.Value(loweredKey{}).(bool)
	return lowered
}

// For such text the analyzers are told the one fact that a C89 declaration
// cannot say: t_assert_fail stops the program. Without it an analyzer goes on
// after a failed assertion. A slice's own source is judged without it.
const (
	cppcheckLibrary = `<?xml version="1.0"?>
<def format="2">
  <function name="t_assert_fail"><noreturn>true</noreturn><arg nr="1"/></function>
</def>
`
	clangFacts = `#include <tartarus_types.h>
void t_assert_fail(t_u32 site) __attribute__((analyzer_noreturn));
`
)

// writeRuntimeFacts writes text to a file of the given name in a new folder,
// which the caller removes.
func writeRuntimeFacts(name, text string) (string, error) {
	dir, err := os.MkdirTemp("", "tartarus-facts-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}

func runL1CppcheckOnce(ctx context.Context, sliceDir string, m *contract.Manifest, files []string) gateOutput {
	cbDir, err := os.MkdirTemp("", "tartarus-cppcheck-*")
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L1-cppcheck-misra", Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-CPPCHECK-TMP",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	defer os.RemoveAll(cbDir)

	args := []string{"--cppcheck-build-dir=" + cbDir}
	if assertsLowered(ctx) {
		library := filepath.Join(cbDir, "tartarus.cfg")
		if err := os.WriteFile(library, []byte(cppcheckLibrary), 0o600); err != nil {
			return gateOutput{
				Gate: diag.GateResult{Name: "L1-cppcheck-misra", Status: diag.StatusFail, Summary: err.Error()},
				Diags: []diag.Diagnostic{{
					Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-CPPCHECK-TMP",
					Severity: "error", Message: err.Error(),
				}},
			}
		}
		args = append(args, "--library="+library)
	}
	args = append(args,
		cppcheckStdFlag(m),
		"--enable=warning,style,performance,portability",
		"--addon=misra",
		"--xml",
		"--xml-version=2",
		"-I"+includeDir(),
		"-I"+sliceDir,
	)
	args = append(args, depIncludeArgs(m)...)
	args = append(args, u64OptIncludeArgs("analysis", m.EffectiveCompliance())...)
	args = append(args, files...)

	res := runCmd(ctx, AnalyzerTimeout, nil, sliceDir, "cppcheck", args...)
	g := diag.GateResult{Name: "L1-cppcheck-misra", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds()}
	if res.TimedOut {
		g.Status = diag.StatusFail
		g.Summary = "timeout"
		return gateOutput{
			Gate: g,
			Diags: []diag.Diagnostic{{
				Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-CPPCHECK-ERROR",
				Severity: "error", Message: fmt.Sprintf("cppcheck timed out after %s", AnalyzerTimeout),
			}},
		}
	}

	depDirs := make([]string, 0, len(m.ResolvedDeps))
	for _, dep := range m.ResolvedDeps {
		depDirs = append(depDirs, dep.Dir)
	}
	// The 8.7 disapplication covers every public header of the slice: the
	// manifest header and the headers its generated entries emit (CP 7.8: a
	// slice may hold several generated instances, each with its own header).
	publicHeaders := strings.Join(append([]string{m.Header}, m.GeneratedHeaders()...), ",")
	ds, err := diag.ParseCppcheckXMLForSlice("L1-cppcheck-misra", sliceDir, publicHeaders, res.Stderr, depDirs...)
	if err != nil {
		g.Status = diag.StatusFail
		return gateOutput{
			Gate: g,
			Diags: []diag.Diagnostic{{
				Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-CPPCHECK-PARSE",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	if len(ds) > 0 {
		g.Status = diag.StatusFail
		return gateOutput{Gate: g, Diags: ds}
	}
	if res.ExitCode != 0 {
		g.Status = diag.StatusFail
		return gateOutput{
			Gate: g,
			Diags: []diag.Diagnostic{{
				Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-CPPCHECK-ERROR",
				Severity: "error", Message: strings.TrimSpace(res.Stderr),
			}},
		}
	}
	return gateOutput{Gate: g}
}

func lintOwnedRootArgs() []string {
	args := []string{"--owned-root=" + includeDir(), "--owned-root=" + archDir()}
	for _, root := range []string{filepath.Dir(includeDir()), "/workspace/src"} {
		for _, dir := range []string{"include", "arch", "core", "examples", "tools", "internal/export"} {
			args = append(args, "--owned-root="+filepath.Join(root, dir))
		}
	}
	return args
}

// Layer 1 runs once for all lanes. Enforce the shortest measured prefix.
// With no measurements, omit the flag and use the lint's Q40 default.
func externalIdentifierArgs(profile []byte) ([]string, error) {
	var p ImplProfile
	if len(profile) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(profile, &p); err != nil {
		return nil, err
	}
	limit := 0
	for _, lane := range p.Lanes {
		if lane.Error != "" || (lane.Values == nil && lane.NotProbed == "") {
			return nil, fmt.Errorf("missing external identifier measurement for %s: %s", lane.Lane, lane.Error)
		}
		if lane.Values == nil {
			continue
		}
		names := lane.Values.ExtNameSignificance
		if names.Significant <= 0 || !names.CaseSensitive {
			return nil, fmt.Errorf("unsupported external identifier profile for %s", lane.Lane)
		}
		if limit == 0 || names.Significant < limit {
			limit = names.Significant
		}
	}
	if limit == 0 {
		return nil, nil
	}
	return []string{fmt.Sprintf("--ext-ident-limit=%d", limit)}, nil
}

// lintFault is the finding of a tartarus-lint run that did not finish (CP
// 9.13f): a crash, a timeout or a usage error. It exits 0 for a clean slice
// and 1 for one with findings; after anything else its output says nothing
// about the slice, so the merges that read it do not run either.
func lintFault(gate string, res cmdResult) *diag.Diagnostic {
	what := ""
	switch {
	case res.TimedOut:
		what = fmt.Sprintf("timed out after %s", CompileTimeout)
	case res.Signaled:
		what = "crashed (" + res.SignalName + ")"
	case res.ExitCode != 0 && res.ExitCode != 1:
		what = fmt.Sprintf("failed with exit code %d", res.ExitCode)
	case strings.TrimSpace(res.Stdout) == "":
		what = "printed no result" // a clean run prints []
	default:
		return nil
	}
	msg := "tartarus-lint " + what + " before it had judged the slice."
	if tail := strings.TrimSpace(res.Stderr); tail != "" {
		const most = 2000
		if len(tail) > most {
			tail = tail[len(tail)-most:]
		}
		msg += " " + tail
	}
	return &diag.Diagnostic{
		Gate: gate, Tool: "tartarus-lint", RuleID: "T-LINT-ERROR",
		Severity: "error", Message: msg,
		Hint: "Check the slice with L1-gcc and L1-clang first; when they pass, this is a fault of tartarus-lint: report it with the file that causes it.",
	}
}

func runL1TartarusLint(ctx context.Context, sliceDir string, m *contract.Manifest, incArgs []string, resDir string, allFiles []string, assertFixes bool) gateOutput {
	args := []string{
		"--mode=" + m.Concurrency,
		"--env=" + m.Env,
		"--memory=" + m.Memory,
		"--dialect=" + m.EffectiveSourceDialect(),
		"--slice-dir=" + sliceDir,
		"--slice-name=" + m.Name,
		"--slice-mode=" + m.Mode,
		"--header=" + filepath.Clean(m.Header),
		"--triage=" + m.Triage,
	}
	args = append(args, lintOwnedRootArgs()...)
	identArgs, err := externalIdentifierArgs(impldoc.Profile)
	if err != nil {
		return gateOutput{
			Gate:  diag.GateResult{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: "invalid implementation profile"},
			Diags: []diag.Diagnostic{{Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR", Severity: "error", Message: err.Error()}},
		}
	}
	args = append(args, identArgs...)
	for _, name := range m.TaintSanitizers {
		args = append(args, "--taint-sanitizer="+name)
	}
	// The MISRA C rules use C translation units. Feed them every public
	// header on the analysis include path, including the spill program's.
	if !contract.IsCxxTier(m.EffectiveCompliance()) {
		for _, dep := range contract.SpillManifest(m).ResolvedDeps {
			if dep.Manifest == nil || dep.Manifest.Header == "" {
				return gateOutput{
					Gate:  diag.GateResult{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: "missing dependency header"},
					Diags: []diag.Diagnostic{{Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR", Severity: "error", Message: "missing public header for " + dep.Name}},
				}
			}
			args = append(args, "--ext-ident-header="+filepath.Join(dep.Dir, dep.Manifest.Header))
		}
	}
	for _, dep := range m.ResolvedDeps {
		if dep.Name == "t_os" || dep.Name == "t_host" {
			args = append(args, "--taint-header="+filepath.Join(dep.Dir, dep.Manifest.Header))
		}
	}
	// CP 8.21a: the resource pairs the slice's header and its dependencies'
	// headers declare (@tartarus-resource), for T-M25-D4-13 (Dir 4.13).
	pairs, rerr := m.ResourceFunctions(sliceDir)
	if rerr != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: "malformed @tartarus-resource"},
			Diags: []diag.Diagnostic{{
				Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR", Severity: "error",
				Message: "malformed @tartarus-resource declaration in " + rerr.Error(),
			}},
		}
	}
	if len(pairs.Acquire) > 0 && len(pairs.Release) > 0 {
		args = append(args, "--resource-acquire="+strings.Join(pairs.Acquire, ","), "--resource-release="+strings.Join(pairs.Release, ","))
		if len(pairs.ReleaseAll) > 0 {
			args = append(args, "--resource-release-all="+strings.Join(pairs.ReleaseAll, ","))
		}
	}
	// CP 3.8: a schema_version 2 manifest checks schema=2 stamps against its tier.
	if m.SchemaVersion >= contract.ManifestSchemaV2 {
		args = append(args, "--compliance="+m.EffectiveCompliance())
	}
	// CP 9.13f: a portable slice includes the headers of C89 and no others.
	if m.EffectiveCompliance() == contract.CompliancePortable {
		args = append(args, "--c89-headers")
	}
	if assertFixes {
		args = append(args, "--assert-fixes")
		allFiles = slices.Clone(allFiles)
		for _, file := range m.FormalHarnesses {
			allFiles = append(allFiles, filepath.Join(sliceDir, file))
		}
		for _, file := range m.Benches {
			allFiles = append(allFiles, filepath.Join(sliceDir, file))
		}
	}
	for _, tf := range m.Tests {
		args = append(args, "--test-file="+filepath.Clean(tf))
	}
	for _, sf := range m.SpillFiles() {
		args = append(args, "--test-file="+filepath.Clean(sf))
	}
	lintOutDir, mkErr := os.MkdirTemp("", "tartarus-lint-out-*")
	if mkErr != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: "create lint outdir failed"},
			Diags: []diag.Diagnostic{{
				Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: "create lint outdir: " + mkErr.Error(),
			}},
		}
	}
	defer os.RemoveAll(lintOutDir)
	args = append(args, "--outdir="+lintOutDir)
	stdFlag, _ := contract.StdFlag(m)
	args = append(args, allFiles...)
	// CP 8.16: glibc's <ctype.h> expands isdigit(c) and friends into a table
	// lookup macro, which hides the call T-L1-CTYPE-CAST (Rule 21.13) checks.
	// __NO_CTYPE is glibc's own switch for plain function declarations; it is
	// set for this analysis only and never for a build.
	args = append(args, "--", stdFlag, "-D__NO_CTYPE")
	if resDir != "" {
		args = append(args, "-resource-dir="+resDir)
	}
	args = append(args, incArgs...)

	// Ensure tmp exists for any clang driver temp paths inside read-only containers
	env := []string{"TMPDIR=" + os.TempDir()}
	res := runCmd(ctx, CompileTimeout, env, sliceDir, "tartarus-lint", args...)
	g := diag.GateResult{Name: "L1-tartarus-lint", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds()}
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		g.Summary = "tartarus-lint " + stdFlagLabel(m)
	}
	var ds []diag.Diagnostic
	var lockOrder *diag.LockOrderReport
	var stackRep *diag.StackReport
	if fault := lintFault("L1-tartarus-lint", res); fault != nil {
		ds = append(ds, *fault) // the checks below do not read its output
	} else {
		ds, lockOrder, stackRep = lintFindings(lintOutDir, sliceDir, m, res)
	}
	// CP 4.1: Tier 0 (portable) slices may never include tartarus_u64opt.h.
	if m.EffectiveCompliance() == contract.CompliancePortable {
		ds = append(ds, harnessHeaderDiags(sliceDir, m)...)
		for _, rel := range sliceSuppressionFiles(m) {
			b, rerr := os.ReadFile(filepath.Join(sliceDir, rel))
			if rerr != nil {
				continue
			}
			for _, lineNo := range scanU64OptIncludes(string(b)) {
				ds = append(ds, diag.Diagnostic{
					Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-L1-TIER0-U64OPT",
					Severity: "error", File: filepath.ToSlash(rel), Line: lineNo,
					Message: "tartarus_u64opt.h requires Tier 1 (compliance: c89_lp64) or higher; Tier 0 (portable) slices must use opaque t_u64 instead",
					Hint:    "Remove #include \"tartarus_u64opt.h\" and use opaque t_u64 for Tier 0, or declare compliance: c89_lp64 for LP64-only slices.",
				})
			}
		}
	}
	// CP 4.6 (D6): kernel profile forbids floating-point types and operations.
	if isKernelProfile(m) {
		for _, rel := range sliceSuppressionFiles(m) {
			b, rerr := os.ReadFile(filepath.Join(sliceDir, rel))
			if rerr != nil {
				continue
			}
			for _, h := range scanKernelFloat(string(b)) {
				ds = append(ds, diag.Diagnostic{
					Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-L1-KERNEL-NO-FLOAT",
					Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
					Message: fmt.Sprintf("floating-point construct %q is forbidden in the gnu11_kernel profile", h.Token),
					Hint:    "Replace floating-point types and operations with integer or fixed-point arithmetic (kernel code runs with -mgeneral-regs-only).",
				})
			}
		}
	}
	probeDiags, probeDuration := runStaticChecks(ctx, sliceDir, m)
	ds = append(ds, probeDiags...)
	g.DurationMs += probeDuration.Milliseconds()
	hasErrors := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Severity != "note" })
	if hasErrors || res.ExitCode != 0 {
		g.Status = diag.StatusFail
		if len(ds) == 0 {
			ds = []diag.Diagnostic{{
				Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: strings.TrimSpace(res.Stderr),
			}}
		}
		return gateOutput{Gate: g, Diags: ds, LockOrder: lockOrder, Stack: stackRep}
	}
	return gateOutput{Gate: g, Diags: ds, LockOrder: lockOrder, Stack: stackRep}
}

// lintFindings reads what a finished tartarus-lint run wrote: its findings,
// and the files it leaves for the checks over all translation units.
func lintFindings(lintOutDir, sliceDir string, m *contract.Manifest, res cmdResult) ([]diag.Diagnostic, *diag.LockOrderReport, *diag.StackReport) {
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", res.Stdout)
	if err != nil {
		return []diag.Diagnostic{{
			Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-LINT-PARSE",
			Severity: "error", Message: err.Error() + " stderr=" + strings.TrimSpace(res.Stderr),
		}}, nil, nil
	}
	// CP 8.1: apply MISRA C:2025 tier severity in Go (Tier 0 GRP vs Tiers 1-3).
	diag.ApplyComplianceSeverity(ds, m.EffectiveCompliance())
	// CP 9.2: merge per-TU lock-order edges and detect cross-TU cycles (Dir 5.2).
	var lockOrder *diag.LockOrderReport
	if m.Concurrency == "concurrent" {
		lo, loDiags, loErr := runLockOrderMerge(lintOutDir)
		if loErr != nil {
			ds = append(ds, diag.Diagnostic{
				Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: "lock-order merge failed: " + loErr.Error(),
			})
		} else {
			lockOrder = lo
			ds = append(ds, loDiags...)
		}
	}
	// CP 9.10 & CP 9.13: load the cross-TU call graph once for both cumulative
	// stack budgets (Q27, A4) and Dir 5.3 thread-creation reachability (Q25).
	var stackRep *diag.StackReport
	var callAdj map[string][]string
	hasProductionC := len(sliceSourcePaths(sliceDir, m, "")) > 0
	cg, cgErr := loadCallGraph(lintOutDir, hasProductionC)
	if cgErr != nil {
		ds = append(ds, diag.Diagnostic{
			Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: "stack-graph merge failed: " + cgErr.Error(),
		})
	} else {
		callAdj = cg.conservativeAdj
		bounds, bErr := applicableLaneStackBounds(m)
		if bErr != nil {
			ds = append(ds, diag.Diagnostic{
				Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: "stack-graph merge failed: " + bErr.Error(),
			})
		} else {
			sr, srDiags, srErr := cg.evaluateStack(m, bounds)
			if srErr != nil {
				ds = append(ds, diag.Diagnostic{
					Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
					Severity: "error", Message: "stack-graph merge failed: " + srErr.Error(),
				})
			} else {
				stackRep = sr
				ds = append(ds, srDiags...)
			}
		}
	}
	tcDiags, tcErr := runThreadCreateMerge(lintOutDir, sliceDir, m, callAdj)
	if tcErr != nil {
		ds = append(ds, diag.Diagnostic{
			Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: "thread-create merge failed: " + tcErr.Error(),
		})
	} else {
		ds = append(ds, tcDiags...)
	}
	return ds, lockOrder, stackRep
}

// isNonBlockingThreadInfo reports whether d is the informational Dir 5.3
// thread-creation notice emitted for foreign_quarantine slices (CP 9.13).
// All other diagnostics keep their existing blocking semantics.
func isNonBlockingThreadInfo(d diag.Diagnostic) bool {
	return d.Severity == "info" && d.RuleID == threadCreateRule && d.Gate == "L1-quarantine-shell"
}

func quarantineToolChecks(ctx context.Context, in layer1Input) []layer1Check {
	sliceDir, srcs, incArgs, dialect := in.sliceDir, in.srcs, in.incArgs, in.m.EffectiveForeignDialect()
	gccBin, clangBin := "gcc", "clang-20"
	if dialect == "c++17" || in.m.HasCppSources() {
		gccBin, clangBin = "g++", "clang++-20"
	}
	return []layer1Check{
		{"L1-gcc", func() gateOutput {
			args := []string{"-std=" + dialect, "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}
			args = append(args, incArgs...)
			args = append(args, srcs...)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, gccBin, args...)
			g := diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds(), Summary: dialect}
			if res.ExitCode == 0 {
				return gateOutput{Gate: g}
			}
			g.Status = diag.StatusFail
			ds := diag.ParseCompilerDiagnostics("L1-gcc", gccBin, res.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L1-gcc", Tool: gccBin, RuleID: "T-GCC-ERROR",
					Severity: "error", Message: strings.TrimSpace(res.Stderr),
				}}
			}
			return gateOutput{Gate: g, Diags: ds}
		}},
		{"L1-clang", func() gateOutput {
			args := []string{"-std=" + dialect, "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}
			args = append(args, incArgs...)
			args = append(args, srcs...)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, clangBin, args...)
			g := diag.GateResult{Name: "L1-clang", Status: diag.StatusPass, DurationMs: res.Duration.Milliseconds(), Summary: dialect}
			if res.ExitCode == 0 {
				return gateOutput{Gate: g}
			}
			g.Status = diag.StatusFail
			ds := diag.ParseCompilerDiagnostics("L1-clang", clangBin, res.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L1-clang", Tool: clangBin, RuleID: "T-CLANG-ERROR",
					Severity: "error", Message: strings.TrimSpace(res.Stderr),
				}}
			}
			return gateOutput{Gate: g, Diags: ds}
		}},
	}
}

func quarantineLintChecks(ctx context.Context, in layer1Input) []layer1Check {
	dialect, lintTargets := in.m.EffectiveForeignDialect(), in.allC
	if dialect == "c++17" || in.m.HasCppSources() {
		lintTargets = in.srcs
	}
	return []layer1Check{{"L1-quarantine-shell", func() gateOutput {
		return runL1QuarantineShell(ctx, in.sliceDir, in.m, dialect, in.m.EffectiveQuarantineCaps(), in.incArgs, in.resDir, lintTargets)
	}}}
}

func runL1QuarantineShell(
	ctx context.Context,
	sliceDir string,
	m *contract.Manifest,
	dialect string,
	caps contract.QuarantineCaps,
	incArgs []string,
	resDir string,
	targets []string,
) gateOutput {
	args := []string{
		"--quarantine",
		fmt.Sprintf("--max-shell-loc=%d", caps.MaxShellLOC),
		fmt.Sprintf("--max-func-lines=%d", caps.MaxFuncLines),
		fmt.Sprintf("--max-complexity=%d", caps.MaxComplexity),
		"--mode=" + m.Concurrency,
		"--env=" + m.Env,
		"--memory=" + m.Memory,
		"--dialect=" + dialect,
		"--slice-dir=" + sliceDir,
		"--header=" + filepath.Clean(m.Header),
	}
	args = append(args, lintOwnedRootArgs()...)
	for _, tf := range m.Tests {
		args = append(args, "--test-file="+filepath.Clean(tf))
	}
	for _, gf := range m.GeneratedOutputPaths() {
		args = append(args, "--generated-file="+filepath.Clean(gf))
	}
	lintOutDir, outErr := os.MkdirTemp("", "tartarus-lint-qout-*")
	if outErr != nil {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L1-quarantine-shell",
				Status:  diag.StatusFail,
				Summary: "failed to create temp outdir for thread-creation scan",
			},
			Diags: []diag.Diagnostic{{
				Gate: "L1-quarantine-shell", Tool: "tartarus", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: outErr.Error(),
			}},
		}
	}
	defer os.RemoveAll(lintOutDir)
	args = append(args, "--outdir="+lintOutDir)
	args = append(args, targets...)
	args = append(args, "--", "-std="+dialect)
	if resDir != "" {
		args = append(args, "-resource-dir="+resDir)
	}
	args = append(args, incArgs...)

	env := []string{"TMPDIR=" + os.TempDir()}
	res := runCmd(ctx, CompileTimeout, env, sliceDir, "tartarus-lint", args...)
	g := diag.GateResult{
		Name:       "L1-quarantine-shell",
		Status:     diag.StatusPass,
		DurationMs: res.Duration.Milliseconds(),
		Summary:    fmt.Sprintf("%s shell caps %d/%d/%d", dialect, caps.MaxShellLOC, caps.MaxFuncLines, caps.MaxComplexity),
	}

	if fault := lintFault("L1-quarantine-shell", res); fault != nil {
		g.Status = diag.StatusFail
		return gateOutput{Gate: g, Diags: []diag.Diagnostic{*fault}}
	}
	ds, err := diag.ParseTartarusLintJSON("L1-quarantine-shell", res.Stdout)
	if err != nil {
		g.Status = diag.StatusFail
		return gateOutput{
			Gate: g,
			Diags: []diag.Diagnostic{{
				Gate: "L1-quarantine-shell", Tool: "tartarus-lint", RuleID: "T-LINT-PARSE",
				Severity: "error", Message: err.Error() + " stderr=" + strings.TrimSpace(res.Stderr),
			}},
		}
	}
	tcDiags, tcErr := runThreadCreateMerge(lintOutDir, sliceDir, m, nil)
	if tcErr != nil {
		ds = append(ds, diag.Diagnostic{
			Gate: "L1-quarantine-shell", Tool: "tartarus", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: "thread-create merge failed: " + tcErr.Error(),
		})
	} else {
		ds = append(ds, tcDiags...)
	}
	hasErrors := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return !isNonBlockingThreadInfo(d) })
	if hasErrors || res.ExitCode != 0 {
		g.Status = diag.StatusFail
		if !hasErrors {
			ds = append(ds, diag.Diagnostic{
				Gate: "L1-quarantine-shell", Tool: "tartarus-lint", RuleID: "T-LINT-ERROR",
				Severity: "error", Message: strings.TrimSpace(res.Stderr),
			})
		}
		return gateOutput{Gate: g, Diags: ds}
	}
	return gateOutput{Gate: g, Diags: ds}
}
