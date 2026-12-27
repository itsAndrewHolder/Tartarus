package gates

import (
	"context"
	"encoding/json"
	"errors"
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
	// seen are the items of the gate's plan that this part looked at to their
	// end (CP 9.13i), and lost says what it could not look at, which fails the
	// gate. hints are what went wrong elsewhere, said only beside a gap.
	seen, lost, hints []string
	// reached are the functions that one passing proof went through (CP 9.13l), and
	// reachedOn those of all proofs of a gate, by backend variant.
	reached   []string
	reachedOn []map[string]bool
	// asked: every proof said what it reaches. After one that failed, a function
	// that is missing in reachedOn may be there all the same (CP 9.13m).
	asked bool
	// moreSteps counts the proofs that were asked with more loop steps than
	// cbmc_unwind (CP 9.13m).
	moreSteps int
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
	run  func(*account) verdict
}

// runLayer1Checks runs the checks want names, side by side, in list order.
// Each gets the account of its plan, and only the account can say "pass".
func runLayer1Checks(sliceDir string, plans map[string]gatePlan, checks []layer1Check, want gateFilter) []gateOutput {
	checks = slices.DeleteFunc(checks, func(c layer1Check) bool { return !want.wants(c.gate) })
	outputs := make([]gateOutput, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outputs[i] = newAccount(c.gate, sliceDir, plans[c.gate]).result(c.run)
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
	m, srcs, allC, incArgs := in.m, in.srcs, in.allC, in.incArgs
	if m.Triage == "foreign_quarantine" {
		return quarantineToolChecks(ctx, in)
	}
	return []layer1Check{
		{"L1-gcc", func(a *account) verdict { return runL1GCC(ctx, a, m, incArgs, allC) }},
		{"L1-clang", func(a *account) verdict { return runL1Clang(ctx, a, m, incArgs, allC) }},
		{"L1-clang-tidy", func(a *account) verdict { return runL1ClangTidy(ctx, a, m, incArgs, in.resDir, srcs) }},
		{"L1-cppcheck-misra", func(a *account) verdict { return runL1Cppcheck(ctx, a, m, srcs) }},
		{"L1-c23-forward", func(a *account) verdict { return runL1C23Forward(ctx, a, incArgs, allC) }},
	}
}

// layer1LintChecks are the gates of the "layer1" invocation.
func layer1LintChecks(ctx context.Context, in layer1Input, assertFixes bool) []layer1Check {
	sliceDir, m, allC := in.sliceDir, in.m, in.allC
	if m.Triage == "foreign_quarantine" {
		return quarantineLintChecks(ctx, in)
	}
	return []layer1Check{
		{"L1-tartarus-lint", func(a *account) verdict {
			return runL1TartarusLint(ctx, a, m, in.incArgs, in.resDir, allC, assertFixes)
		}},
		{"L1-no-suppress", func(a *account) verdict { return runL1NoSuppress(a, m) }},
		{asmGate, func(a *account) verdict { return runL1AsmIsolation(a, m) }},
		{StampJustifiedGate, func(a *account) verdict {
			stamped := append([]string{filepath.Join(sliceDir, filepath.Clean(m.Header))}, allC...)
			for _, gh := range m.GeneratedHeaders() {
				stamped = append(stamped, filepath.Join(sliceDir, filepath.Clean(gh)))
			}
			for _, f := range m.SpillFiles() {
				if contract.IsGeneratedHeaderExt(f) {
					stamped = append(stamped, filepath.Join(sliceDir, filepath.Clean(f)))
				}
			}
			for _, f := range includedFiles(sliceDir, m, stamped) {
				stamped = append(stamped, filepath.Join(sliceDir, f))
			}
			return runL1StampJustified(ctx, a, stamped)
		}},
	}
}

// runLayer1Tools and runLayer1Lint each run one half of Layer 1, as its own
// invocation; runLayer1WithReports runs both.
func runLayer1Tools(ctx context.Context, sliceDir string, m *contract.Manifest) VerifyInvocation {
	return layer1Outcome(runLayer1Checks(sliceDir, layer1Plans(sliceDir, m, sdkPresent(), false), layer1ToolChecks(ctx, newLayer1Input(ctx, sliceDir, m)), nil))
}

func runLayer1Lint(ctx context.Context, sliceDir string, m *contract.Manifest, assertFixes bool) VerifyInvocation {
	return layer1Outcome(runLayer1Checks(sliceDir, layer1Plans(sliceDir, m, sdkPresent(), assertFixes), layer1LintChecks(ctx, newLayer1Input(ctx, sliceDir, m), assertFixes), nil))
}

func runLayer1WithReports(ctx context.Context, sliceDir string, m *contract.Manifest, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, *diag.LockOrderReport, *diag.StackReport) {
	in := newLayer1Input(ctx, sliceDir, m)
	v := layer1Outcome(runLayer1Checks(sliceDir, layer1Plans(sliceDir, m, sdkPresent(), false), append(layer1ToolChecks(ctx, in), layer1LintChecks(ctx, in, false)...), want))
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

// gccAnalyzerArgs run GCC's analyzer. It is a pass over the compiled code, so
// with -fsyntax-only, as L1-gcc had it until CP 9.13i, it never starts and says
// nothing; doc-gcc-analyzer shows a fault that these find.
var gccAnalyzerArgs = []string{"-fanalyzer", "-S", "-o", "/dev/null"}

func runL1GCC(ctx context.Context, a *account, m *contract.Manifest, incArgs, files []string) verdict {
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
		)
		args = append(args, gccAnalyzerArgs...)
	}
	if isKernelProfile(m) {
		args = append(args, "-ffreestanding", "-fno-builtin", "-mgeneral-regs-only")
	}
	args = append(args, incArgs...)

	summary := stdFlagLabel(m)
	if isCxx {
		summary = driver + " " + summary
	}
	return a.compiled(ctx, driver, driver, "T-GCC-ERROR", summary, args, files)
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
func runL1C23Forward(ctx context.Context, a *account, incArgs, files []string) verdict {
	std := c23Std(ctx)
	args := []string{
		std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
		"-fsyntax-only",
	}
	args = append(args, incArgs...)

	v := a.compiled(ctx, "gcc", "gcc", "T-C23-FORWARD", "gcc "+std, args, files)
	for i := range v.diags {
		v.diags[i].RuleID = "T-C23-FORWARD"
	}
	return v
}

func runL1Clang(ctx context.Context, a *account, m *contract.Manifest, incArgs, files []string) verdict {
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	driver := driverForCompliance("clang", m.EffectiveCompliance())
	stdFlag, _ := contract.StdFlag(m)
	// Without a limit: clang stops after 20 errors, and a round reports them all.
	args := append(cStdArgs(m), "-Wall", "-Wextra", "-Werror", "-ferror-limit=0")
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

	summary, toolName := stdFlagLabel(m), "clang"
	if isCxx {
		summary, toolName = driver+" "+summary, "clang++"
	}
	return a.compiled(ctx, toolName, driver, "T-CLANG-ERROR", summary, args, files)
}

func runL1ClangTidy(ctx context.Context, a *account, m *contract.Manifest, incArgs []string, resDir string, files []string) verdict {
	if len(files) == 0 { // a slice of assembly only: the plan says so
		return verdict{summary: a.plan.none}
	}
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	// The config names /workspace/src; an exported slice is elsewhere.
	headers := "--header-filter=^(/workspace/src|" + regexp.QuoteMeta(a.sliceDir) + ")/.*"
	var args []string
	if isCxx {
		args = []string{
			// CP 9.13i: a .clang-tidy of the slice would add its own options.
			"--config={}", "--use-color=false",
			"--checks=-*,bugprone-*,clang-analyzer-*,misc-*,modernize-use-nullptr,modernize-use-override,performance-*,-bugprone-easily-swappable-parameters,-misc-non-private-member-variables-in-classes,-misc-include-cleaner",
			"--quiet", headers,
		}
	} else {
		args = []string{
			"--config-file=" + tidyConfigPath(),
			"--quiet", headers,
		}
	}
	// CP 9.13h: the stored profiles say which files the checks ran on.
	profiles, err := os.MkdirTemp("", "tartarus-tidy-*")
	if err != nil {
		return a.fault("clang-tidy", "T-CLANG-TIDY", err.Error(), err.Error())
	}
	defer os.RemoveAll(profiles)
	args = append(args, "--enable-check-profile", "--store-check-profile="+profiles)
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
			return a.fault("clang-tidy", "T-CLANG-TIDY", err.Error(), err.Error())
		}
		defer os.RemoveAll(filepath.Dir(facts))
		args = append(args, "-include", facts)
	}

	res := runCmd(ctx, AnalyzerTimeout, nil, a.sliceDir, "clang-tidy-20", args...)
	combined := res.Stdout + "\n" + res.Stderr
	v := verdict{ms: res.Duration.Milliseconds(), diags: diag.ParseCompilerDiagnostics(a.gate, "clang-tidy", combined)}
	if isCxx {
		v.summary = "clang-tidy-20 " + stdFlagLabel(m)
	}
	if res.broken() || res.ExitCode != 0 && len(v.diags) == 0 {
		fault := a.toolFault("clang-tidy", "T-CLANG-TIDY", res)
		fault.diags = append(v.diags, fault.diags...)
		return fault
	}
	v.failed = res.ExitCode != 0 || len(v.diags) > 0
	if !v.failed {
		for _, line := range strings.Split(res.Stderr, "\n") {
			if line = strings.TrimSpace(line); line != "" && !tidyChatRe.MatchString(line) {
				return a.toolFault("clang-tidy", "T-CLANG-TIDY", res).because(errors.New("it reports nothing, but it says: " + line))
			}
		}
	}
	a.looked(tidyProfiled(profiles))
	return v
}

// tidyChatRe is what clang-tidy says on stderr beside its findings (CP 9.13i).
var tidyChatRe = regexp.MustCompile(`^(?:\[\d+/\d+\] Processing file .*|\d+ warnings? generated\.|Suppressed \d+ warnings? .*|Use -header-filter=.*)$`)

// runL1Cppcheck runs Cppcheck and its MISRA addon on files. A slice with
// backend sources (CP 6.5 source_when) is checked once per backend variant:
// the addon's whole-program rules (8.6: one external definition) must see
// one backend at a time, as every build does. Diagnostics are merged.
//
// CP 9.13l: the proof harnesses follow, each in a run of its own, since each is
// a program of its own.
func runL1Cppcheck(ctx context.Context, a *account, m *contract.Manifest, files []string) verdict {
	v := cppcheckSources(ctx, a, m, files)
	for _, f := range cHarnesses(m) {
		proof := runL1CppcheckOnce(ctx, a, m, harnessLabel, []string{filepath.Join(a.sliceDir, f)})
		v.ms += proof.ms
		if proof.failed && !v.failed {
			v.failed, v.summary = true, proof.summary
		}
		v.diags = append(v.diags, proof.diags...)
	}
	return v
}

// cHarnesses are the proof harnesses that are C: Cppcheck reads no other.
func cHarnesses(m *contract.Manifest) []string {
	var out []string
	for _, f := range m.FormalHarnesses {
		if isCSource(f) {
			out = append(out, filepath.Clean(f))
		}
	}
	return out
}

func cppcheckSources(ctx context.Context, a *account, m *contract.Manifest, files []string) verdict {
	runs := cppcheckRuns(a.sliceDir, m, files)
	if len(runs) == 0 { // a slice of assembly only: the plan says so
		return verdict{summary: a.plan.none}
	}
	if len(runs) == 1 {
		return runL1CppcheckOnce(ctx, a, m, "", runs[0].files)
	}
	var merged verdict
	seen := map[string]bool{}
	labels := make([]string, 0, len(runs))
	for _, r := range runs {
		labels = append(labels, r.label)
		v := runL1CppcheckOnce(ctx, a, m, r.label, r.files)
		merged.ms += v.ms
		if v.failed {
			merged.failed = true
			if merged.summary == "" {
				merged.summary = v.summary
			}
		}
		for _, d := range v.diags {
			key := fmt.Sprintf("%s|%s|%d|%s", d.RuleID, d.File, d.Line, d.Message)
			if !seen[key] {
				seen[key] = true
				merged.diags = append(merged.diags, d)
			}
		}
	}
	if !merged.failed && len(merged.diags) == 0 {
		merged.summary = fmt.Sprintf("%d backends [%s]", len(runs), strings.Join(labels, ", "))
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

// harnessLabel is the label of a run that reads one proof harness.
const harnessLabel = "proof"

// runL1CppcheckOnce runs it on the files of one backend; label is "" for a
// slice with one set of sources.
func runL1CppcheckOnce(ctx context.Context, a *account, m *contract.Manifest, label string, files []string) verdict {
	cbDir, err := os.MkdirTemp("", "tartarus-cppcheck-*")
	if err != nil {
		return a.fault("cppcheck", "T-CPPCHECK-TMP", err.Error(), err.Error())
	}
	defer os.RemoveAll(cbDir)

	args := []string{"--cppcheck-build-dir=" + cbDir}
	if assertsLowered(ctx) {
		library := filepath.Join(cbDir, "tartarus.cfg")
		if err := os.WriteFile(library, []byte(cppcheckLibrary), 0o600); err != nil {
			return a.fault("cppcheck", "T-CPPCHECK-TMP", err.Error(), err.Error())
		}
		args = append(args, "--library="+library)
	}
	args = append(args,
		cppcheckStdFlag(m),
		"--enable=warning,style,performance,portability,information",
		// CP 9.13i: every branch, and up to 64 choices of the preprocessor in one
		// file; what Cppcheck leaves out after that is a finding.
		"--check-level=exhaustive", "--max-configs=64",
		"--addon=misra",
		"--xml",
		"--xml-version=2",
		"-I"+includeDir(),
		"-I"+a.sliceDir,
	)
	args = append(args, depIncludeArgs(m)...)
	args = append(args, u64OptIncludeArgs("analysis", m.EffectiveCompliance())...)
	if label == harnessLabel { // as L5-cbmc builds it
		args = append(args, "-D__CPROVER__", "--include="+cproverHeaderPath())
	}
	args = append(args, files...)

	// CP 9.13i: Cppcheck takes the addon and its library from the folder it
	// runs in, if one is there, so that is never the slice's.
	res := runCmd(ctx, AnalyzerTimeout, nil, cbDir, "cppcheck", args...)
	if res.broken() {
		return a.toolFault("cppcheck", "T-CPPCHECK-ERROR", res)
	}

	depDirs := make([]string, 0, len(m.ResolvedDeps))
	for _, dep := range m.ResolvedDeps {
		depDirs = append(depDirs, dep.Dir)
	}
	// The 8.7 disapplication covers every public header of the slice: the
	// manifest header and the headers its generated entries emit (CP 7.8: a
	// slice may hold several generated instances, each with its own header).
	publicHeaders := strings.Join(append([]string{m.Header}, m.GeneratedHeaders()...), ",")
	ds, err := diag.ParseCppcheckXMLForSlice(a.gate, a.sliceDir, publicHeaders, res.Stderr, depDirs...)
	if err != nil {
		return a.toolFault("cppcheck", "T-CPPCHECK-PARSE", res).because(err)
	}
	if label == harnessLabel {
		ds = ofProofs(a.sliceDir, m, ds)
	}
	if len(ds) == 0 && res.ExitCode != 0 { // after ofProofs: a finding that it drops explains nothing
		return a.toolFault("cppcheck", "T-CPPCHECK-ERROR", res)
	}
	analyzed, err := cppcheckAnalyzed(cbDir)
	if err != nil {
		a.missed(err.Error())
	}
	for _, f := range analyzed {
		if label == harnessLabel {
			a.saw(a.file(f))
			continue
		}
		a.saw(backendItem(label, a.file(f)))
	}
	return verdict{ms: res.Duration.Milliseconds(), failed: len(ds) > 0, diags: ds}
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

func runL1TartarusLint(ctx context.Context, a *account, m *contract.Manifest, incArgs []string, resDir string, allFiles []string, assertFixes bool) verdict {
	sliceDir := a.sliceDir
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
		return a.fault("tartarus", "T-LINT-ERROR", "invalid implementation profile", err.Error())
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
				return a.fault("tartarus", "T-LINT-ERROR", "missing dependency header", "missing public header for "+dep.Name)
			}
			args = append(args, "--ext-ident-header="+filepath.Join(dep.Dir, dep.Manifest.Header))
		}
	}
	for _, dep := range m.ResolvedDeps {
		if dep.Name == "t_os" || dep.Name == "t_host" {
			args = append(args, "--taint-header="+filepath.Join(dep.Dir, dep.Manifest.Header))
		}
	}
	// CP 8.21a, CP 9.16: the pairs that the headers of the slice and of what it
	// uses declare (@tartarus-resource), for T-M25-D4-13 (Dir 4.13), and the
	// headers in which every such function has to be declared.
	pairs, rerr := resourcePairs(sliceDir, m)
	if rerr != nil {
		return a.fault("tartarus", "T-LINT-ERROR", "malformed @tartarus-resource", "malformed @tartarus-resource declaration in "+rerr.Error())
	}
	for _, p := range pairs {
		args = append(args, "--resource-pair="+p.String())
	}
	for _, h := range publicHeaders(sliceDir, m) {
		args = append(args, "--public-header="+h)
	}
	// CP 3.8: a schema_version 2 manifest checks schema=2 stamps against its tier.
	if m.SchemaVersion >= contract.ManifestSchemaV2 {
		args = append(args, "--compliance="+m.EffectiveCompliance())
	}
	// CP 9.13f: a portable slice includes the headers of C89 and no others.
	if m.EffectiveCompliance() == contract.CompliancePortable {
		args = append(args, "--c89-headers")
	}
	harnessArgs := slices.Clone(args)
	args = append(args, textFileArgs(sliceDir, m)...)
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
		return a.fault("tartarus", "T-LINT-ERROR", "create lint outdir failed", "create lint outdir: "+mkErr.Error())
	}
	defer os.RemoveAll(lintOutDir)
	args = append(args, "--outdir="+lintOutDir)
	stdFlag, _ := contract.StdFlag(m)
	args = append(args, allFiles...)
	// CP 8.16: glibc's <ctype.h> expands isdigit(c) and friends into a table
	// lookup macro, which hides the call T-L1-CTYPE-CAST (Rule 21.13) checks.
	// __NO_CTYPE is glibc's own switch for plain function declarations; it is
	// set for this analysis only and never for a build.
	flags := []string{"--", stdFlag, "-D__NO_CTYPE"}
	if resDir != "" {
		flags = append(flags, "-resource-dir="+resDir)
	}
	flags = append(flags, incArgs...)
	args = append(args, flags...)

	// Ensure tmp exists for any clang driver temp paths inside read-only containers
	env := []string{"TMPDIR=" + os.TempDir()}
	res := runCmd(ctx, CompileTimeout, env, sliceDir, "tartarus-lint", args...)
	v := verdict{ms: res.Duration.Milliseconds()}
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		v.summary = "tartarus-lint " + stdFlagLabel(m)
	}
	var ds []diag.Diagnostic
	if fault := lintFault("L1-tartarus-lint", res); fault != nil {
		ds = append(ds, *fault) // the checks below do not read its output
	} else {
		ds, v.lockOrder, v.stack = lintFindings(lintOutDir, sliceDir, m, res)
		a.lintLooked(lintOutDir)
	}
	if !assertFixes && len(m.FormalHarnesses) > 0 {
		found, ms := lintHarnesses(ctx, a, m, harnessArgs, flags)
		ds = append(ds, found...)
		v.ms += ms
	}
	// CP 4.1: Tier 0 (portable) slices may never include tartarus_u64opt.h.
	if m.EffectiveCompliance() == contract.CompliancePortable {
		ds = append(ds, harnessHeaderDiags(a, m)...)
		for _, rel := range sliceTextFiles(sliceDir, m) {
			text, ok := a.readText("text:"+rel, filepath.Join(sliceDir, rel))
			if !ok {
				continue
			}
			for _, lineNo := range scanU64OptIncludes(text) {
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
		for _, rel := range sliceTextFiles(sliceDir, m) {
			text, ok := a.readText("text:"+rel, filepath.Join(sliceDir, rel))
			if !ok {
				continue
			}
			for _, h := range scanKernelFloat(text) {
				ds = append(ds, diag.Diagnostic{
					Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-L1-KERNEL-NO-FLOAT",
					Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
					Message: fmt.Sprintf("floating-point construct %q is forbidden in the gnu11_kernel profile", h.Token),
					Hint:    "Replace floating-point types and operations with integer or fixed-point arithmetic (kernel code runs with -mgeneral-regs-only).",
				})
			}
		}
	}
	probeDiags, probeDuration := runStaticChecks(ctx, a, m)
	v.diags = append(ds, probeDiags...)
	v.ms += probeDuration.Milliseconds()
	if res.ExitCode != 0 && !slices.ContainsFunc(v.diags, blocksLayer1) {
		v.failed = true
		v.diags = append(v.diags, a.toolFault("tartarus-lint", "T-LINT-ERROR", res).diags...)
	}
	return v
}

// publicHeaders are the headers that a slice offers to others: its header, those
// that a generator wrote (the containers of its spill program with them), and
// what one of them includes.
func publicHeaders(sliceDir string, m *contract.Manifest) []string {
	own := append([]string{m.Header}, m.GeneratedHeaders()...)
	if m.Spill != nil {
		for _, g := range m.Spill.Generated {
			own = append(own, g.Outputs...)
		}
	}
	var out []string
	for _, f := range withIncluded(sliceDir, m, slices.DeleteFunc(own, func(f string) bool { return !contract.IsGeneratedHeaderExt(f) })) {
		out = append(out, filepath.ToSlash(filepath.Clean(f)))
	}
	return uniqueStrings(out)
}

// resourcePairs are the pairs that a slice can use: those that any text of its
// own declares, and those of the public headers of its deps and of the deps of
// its spill program.
func resourcePairs(sliceDir string, m *contract.Manifest) ([]contract.ResourcePair, error) {
	var paths []string
	for _, f := range uniqueStrings(append(publicHeaders(sliceDir, m), hiddenTextFiles(sliceDir, m)...)) {
		if !contract.IsAsmSource(f) {
			paths = append(paths, filepath.Join(sliceDir, f))
		}
	}
	for _, d := range contract.SpillManifest(m).ResolvedDeps {
		if d.Manifest != nil {
			for _, h := range publicHeaders(d.Dir, d.Manifest) {
				paths = append(paths, filepath.Join(d.Dir, h))
			}
		}
	}
	return contract.ReadResourcePairs(sliceDir, paths)
}

// textFileArgs names every C text of the slice for tartarus-lint, which searches
// each for hidden characters (T-L1-UNICODE-BIDI, CP 9.15), also what it does not
// parse: assembly, a benchmark, an oracle, a negative probe, a header that no
// source includes. The rule holds for every tier and for a quarantined slice.
func textFileArgs(sliceDir string, m *contract.Manifest) []string {
	var args []string
	for _, f := range hiddenTextFiles(sliceDir, m) {
		args = append(args, "--text-file="+filepath.Join(sliceDir, f))
	}
	for _, f := range asmOnlyTexts(sliceDir, m) {
		args = append(args, "--asm-text="+filepath.Join(sliceDir, f))
	}
	return args
}

var namedAsC = regexp.MustCompile(`(?i)\.(c|h)(c|h|pp|xx)?$`)

// asmOnlyTexts are the files that assembly includes and no C text does, but not
// those whose names say that they are C, such as a header. Their comments are
// those of an assembler.
func asmOnlyTexts(sliceDir string, m *contract.Manifest) []string {
	files := hiddenTextFiles(sliceDir, m)
	under := func(files []string) []string {
		var paths []string
		for _, f := range files {
			paths = append(paths, filepath.Join(sliceDir, f))
		}
		return includedFiles(sliceDir, m, paths)
	}
	isAsm := func(f string) bool { return contract.IsAsmSource(f) }
	fromAsm := slices.DeleteFunc(under(slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !isAsm(f) })), isAsm)
	fromC := under(slices.DeleteFunc(files, func(f string) bool { return isAsm(f) || slices.Contains(fromAsm, f) }))
	return slices.DeleteFunc(fromAsm, func(f string) bool { return namedAsC.MatchString(f) || slices.Contains(fromC, f) })
}

// hiddenTextFiles are the C, C++ and assembly texts of the slice: what the
// manifest names, with the probes and the two oracles, and what one of them
// includes. tree_sources are not among them: they are files of Tartarus itself,
// built into the program, and TestNoHiddenText reads them.
func hiddenTextFiles(sliceDir string, m *contract.Manifest) []string {
	files, texts := proofsAndBenches(m), *m
	for _, probe := range m.NegativeProbes {
		files = append(files, probe.File)
	}
	if m.BenchOracle != nil {
		files = append(files, m.BenchOracle.Sources...)
	}
	if m.LegacyOracle != nil {
		files = append(files, m.LegacyOracle.Sources...)
		texts.IncludeDirs = slices.Concat(m.IncludeDirs, m.LegacyOracle.IncludeDirs)
	}
	return sliceTextFiles(sliceDir, &texts, files...)
}

// lintHarnesses judges the proof harnesses, and what only they include, as test
// code (CP 9.13l). It is a run of its own: a harness is a program that only the
// prover builds, with the prover's declarations in front of it, and what it uses
// says nothing about the slice's own program.
func lintHarnesses(ctx context.Context, a *account, m *contract.Manifest, args, flags []string) ([]diag.Diagnostic, int64) {
	const gate = "L1-tartarus-lint"
	outDir, err := os.MkdirTemp("", "tartarus-lint-proofs-*")
	if err != nil {
		return a.fault("tartarus", "T-LINT-ERROR", "create lint outdir failed", "create lint outdir: "+err.Error()).diags, 0
	}
	defer os.RemoveAll(outDir)
	own := proofTexts(a.sliceDir, m)
	args = append(slices.Clone(args), "--outdir="+outDir)
	for _, f := range own {
		args = append(args, "--test-file="+f)
	}
	for _, f := range m.FormalHarnesses {
		args = append(args, filepath.Join(a.sliceDir, filepath.Clean(f)))
	}
	args = append(args, flags...)
	args = append(args, "-D__CPROVER__")
	if !contract.IsCxxTier(m.EffectiveCompliance()) {
		args = append(args, "-include", cproverHeaderPath())
	}
	res := runCmd(ctx, CompileTimeout, []string{"TMPDIR=" + os.TempDir()}, a.sliceDir, "tartarus-lint", args...)
	ms := res.Duration.Milliseconds()
	if fault := lintFault(gate, res); fault != nil {
		return []diag.Diagnostic{*fault}, ms
	}
	found, err := diag.ParseTartarusLintJSON(gate, res.Stdout)
	if err != nil {
		return a.toolFault("tartarus-lint", "T-LINT-PARSE", res).because(err).diags, ms
	}
	a.lintLooked(outDir)
	diag.ApplyComplianceSeverity(found, m.EffectiveCompliance())
	return ofProofs(a.sliceDir, m, found), ms
}

// notOfProofs are the rules that a proof harness need not keep (CP 9.13l). It is
// no part of any product, only the prover builds it, and its text is locked: a
// rule stands here because a harness of ours breaks it, and leaves when that
// harness is written again. Every other rule holds for a harness too.
var notOfProofs = map[string]bool{
	// An object without a value stands for any value: the prover tries them all.
	"T-CPPCHECK-uninitvar": true,
	// The prover runs the operands in one order.
	"T-M25-R13-2": true,
	// A case that cannot happen is written down so that the prover shows it.
	"T-CPPCHECK-duplicateExpression": true, "T-CPPCHECK-redundantInitialization": true,
	"T-CPPCHECK-redundantAssignment": true, "T-CPPCHECK-unreadVariable": true,
	// Cppcheck takes the array of char name[] = "f" for a pointer (examples/host_cat).
	"T-MISRA-7.4": true,
	// Form: where a name stands, how a line looks, which type a literal has.
	"T-L1-LINE-LEN": true, "T-CPPCHECK-variableScope": true, "T-CPPCHECK-constVariablePointer": true,
	"T-MISRA-4.1": true, "T-MISRA-8.7": true, "T-MISRA-8.9": true, "T-MISRA-9.3": true,
	"T-MISRA-10.4": true, "T-MISRA-10.6": true, "T-MISRA-10.8": true,
	"T-MISRA-12.1": true, "T-MISRA-15.7": true, "T-MISRA-17.8": true,
}

// ofText are the rules for the characters of a text (source_text.cpp).
var ofText = map[string]bool{"T-L1-UNICODE-BIDI": true, "T-L1-TEXT-UTF8": true, "T-L1-TEXT-ASCII": true}

// ofProofs drops what an analyzer of the proof harnesses says of other files,
// which their own runs judge, and the rules that a harness need not keep. What a
// text may hold is asked of every file that the prover reads, also of one that
// only an #include of a macro names and that no list therefore has.
func ofProofs(sliceDir string, m *contract.Manifest, ds []diag.Diagnostic) []diag.Diagnostic {
	own := proofTexts(sliceDir, m)
	return slices.DeleteFunc(ds, func(d diag.Diagnostic) bool {
		return notOfProofs[d.RuleID] || !ofText[d.RuleID] && d.File != "" && !slices.Contains(own, filepath.ToSlash(filepath.Clean(d.File)))
	})
}

// proofTexts are the proof harnesses of the slice and the files that only they
// include.
func proofTexts(sliceDir string, m *contract.Manifest) []string {
	var harnesses, others []string
	for _, f := range m.FormalHarnesses {
		harnesses = append(harnesses, filepath.ToSlash(filepath.Clean(f)))
	}
	for _, f := range slices.Concat([]string{m.Header}, m.AllSources(), m.Tests, m.GeneratedHeaders(), m.SpillFiles(), m.FormalModels) {
		others = append(others, filepath.ToSlash(filepath.Clean(f)))
	}
	others = withIncluded(sliceDir, m, others)
	return slices.DeleteFunc(uniqueStrings(withIncluded(sliceDir, m, harnesses)), func(f string) bool {
		return !slices.Contains(harnesses, f) && slices.Contains(others, filepath.ToSlash(f))
	})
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
	kinds := []string{"stackgraph"}
	if m.Concurrency == "concurrent" {
		kinds = append(kinds, "lockorder")
	}
	for _, missing := range missingUnitFiles(lintOutDir, sliceDir, m, kinds) {
		ds = append(ds, diag.Diagnostic{
			Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-LINT-ERROR", Severity: "error",
			Message: missing + ", so the check over all files of the slice would leave that file out",
		})
	}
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

// missingUnitFiles (CP 9.13h) names the files tartarus-lint did not leave: it
// writes one of each kind for every C source of the slice, also when there is
// nothing to say in it.
func missingUnitFiles(lintOutDir, sliceDir string, m *contract.Manifest, kinds []string) []string {
	var missing []string
	for _, src := range sliceSourcePaths(sliceDir, m, "") {
		tu := sliceItem(sliceDir, src)
		for _, kind := range kinds {
			name := kind + "." + strings.ReplaceAll(tu, "/", "__") + ".json"
			raw, err := os.ReadFile(filepath.Join(lintOutDir, name))
			if err != nil {
				missing = append(missing, "tartarus-lint left no "+name)
				continue
			}
			var doc struct {
				TU string `json:"tu"`
			}
			if json.Unmarshal(raw, &doc) != nil || doc.TU != tu {
				missing = append(missing, name+" is not about "+tu)
			}
		}
	}
	return missing
}

// isNonBlockingThreadInfo reports whether d is the informational Dir 5.3
// thread-creation notice emitted for foreign_quarantine slices (CP 9.13).
// All other diagnostics keep their existing blocking semantics.
func isNonBlockingThreadInfo(d diag.Diagnostic) bool {
	return d.Severity == "info" && d.RuleID == threadCreateRule && d.Gate == "L1-quarantine-shell"
}

func quarantineToolChecks(ctx context.Context, in layer1Input) []layer1Check {
	srcs, dialect := in.srcs, in.m.EffectiveForeignDialect()
	gccBin, clangBin := "gcc", "clang-20"
	if dialect == "c++17" || in.m.HasCppSources() {
		gccBin, clangBin = "g++", "clang++-20"
	}
	args := append([]string{"-std=" + dialect, "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}, in.incArgs...)
	return []layer1Check{
		{"L1-gcc", func(a *account) verdict {
			return a.compiled(ctx, gccBin, gccBin, "T-GCC-ERROR", dialect, args, srcs)
		}},
		{"L1-clang", func(a *account) verdict {
			return a.compiled(ctx, clangBin, clangBin, "T-CLANG-ERROR", dialect, args, srcs)
		}},
	}
}

func quarantineLintChecks(ctx context.Context, in layer1Input) []layer1Check {
	dialect, lintTargets := in.m.EffectiveForeignDialect(), in.allC
	if dialect == "c++17" || in.m.HasCppSources() {
		lintTargets = in.srcs
	}
	return []layer1Check{{"L1-quarantine-shell", func(a *account) verdict {
		return runL1QuarantineShell(ctx, a, in.m, dialect, in.m.EffectiveQuarantineCaps(), in.incArgs, in.resDir, lintTargets)
	}}}
}

func runL1QuarantineShell(
	ctx context.Context,
	a *account,
	m *contract.Manifest,
	dialect string,
	caps contract.QuarantineCaps,
	incArgs []string,
	resDir string,
	targets []string,
) verdict {
	sliceDir := a.sliceDir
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
	args = append(args, textFileArgs(sliceDir, m)...)
	lintOutDir, outErr := os.MkdirTemp("", "tartarus-lint-qout-*")
	if outErr != nil {
		return a.fault("tartarus", "T-LINT-ERROR", "failed to create temp outdir for thread-creation scan", outErr.Error())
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
	v := verdict{
		ms:      res.Duration.Milliseconds(),
		summary: fmt.Sprintf("%s shell caps %d/%d/%d", dialect, caps.MaxShellLOC, caps.MaxFuncLines, caps.MaxComplexity),
	}
	if fault := lintFault(a.gate, res); fault != nil {
		v.failed, v.diags = true, []diag.Diagnostic{*fault}
		return v
	}
	ds, err := diag.ParseTartarusLintJSON(a.gate, res.Stdout)
	if err != nil {
		v.failed, v.diags = true, a.toolFault("tartarus-lint", "T-LINT-PARSE", res).because(err).diags
		return v
	}
	tcDiags, tcErr := runThreadCreateMerge(lintOutDir, sliceDir, m, nil)
	if tcErr != nil {
		ds = append(ds, diag.Diagnostic{
			Gate: a.gate, Tool: "tartarus", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: "thread-create merge failed: " + tcErr.Error(),
		})
	} else {
		ds = append(ds, tcDiags...)
	}
	a.lintLooked(lintOutDir)
	hasErrors := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return !isNonBlockingThreadInfo(d) })
	if res.ExitCode != 0 && !hasErrors {
		ds = append(ds, a.toolFault("tartarus-lint", "T-LINT-ERROR", res).diags...)
	}
	v.failed, v.diags = hasErrors || res.ExitCode != 0, ds
	return v
}
