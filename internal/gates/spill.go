package gates

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/core"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.19 (Q39b): L4-spill proves that paging never changes behaviour. A
// paged container slice declares a workload (manifest "spill") that runs
// its container all-resident ("all") and with the minimum cache of one
// resident frame ("min"), and the gate runs "min" again under each fault
// kind of the test-only backend that a spill dependency declares
// (core/t_spill/t_spill_fault.c), once transient and once permanent. The
// T_DIFF traces must equal the all-resident run's; a permanent fault must
// end the trace with fault=BACKEND_FAULT and a passing invariant check
// after an unchanged prefix, and report DEGRADED_RESIDENT_ONLY.
const (
	spillGate        = "L4-spill"
	spillRuleDiverge = "T-L4-SPILL-DIVERGENCE"
	spillRuleVacuous = "T-L4-SPILL-VACUOUS"
	spillRuleNoLoad  = "T-L4-SPILL-NO-WORKLOAD"
	spillRuleCompile = "T-L4-SPILL-COMPILE"
	spillDoctorGate  = "doc-spill"
)

// spillPagedKinds are the generated container kinds that page through
// t_page and can spill (CP 7.19a, 7.24); each needs a workload.
var spillPagedKinds = []string{"pool", "vec", "map", "sb", "list"}

// spillFaultKinds are the fault kinds of t_spill_fault.h, in its order.
var spillFaultKinds = []string{"open-fail", "read-fail", "write-fail", "short-write", "disk-full"}

// spillFaultNth is the first file call a plan fails: call 1 of each op is
// the paging probe's own round trip, so call 2 reaches the container's store.
const spillFaultNth = "2"

// spillRedirects are the t_os entry points the gate redirects, in the spill
// dependencies' objects only, to the fault backend.
var spillRedirects = [][2]string{
	{"t_os_temp_open", "t_spill_fault_temp_open"},
	{"t_os_read", "t_spill_fault_read"},
	{"t_os_write", "t_spill_fault_write"},
}

var spillKindRe = regexp.MustCompile(`--kind\s+(\S+)`)

// spillContainerKinds returns the kinds of the slice's generated containers.
func spillContainerKinds(m *contract.Manifest) []string {
	var kinds []string
	for _, g := range m.Generated {
		if !strings.Contains(g.Command, " container ") {
			continue
		}
		if k := spillKindRe.FindStringSubmatch(g.Command); k != nil && !slices.Contains(kinds, k[1]) {
			kinds = append(kinds, k[1])
		}
	}
	return kinds
}

// spillMemorySkipReason is L4-spill's skip for a slice whose memory policy
// has no page space. It follows from the manifest alone, which the gate key
// covers, so the gate cache stores it (CP 8.21e: before, the whole layer4
// invocation of every no_alloc and static slice ran again on every check).
// TestSpillMemorySkipReason keeps it equal to spillApplies' own text.
func spillMemorySkipReason(memory string) string {
	return fmt.Sprintf("memory is %q: no page space can spill", memory)
}

// spillApplies decides whether L4-spill runs on m: ok, or the skip or
// failure that replaces the run.
func spillApplies(m *contract.Manifest) (gateOutput, bool) {
	skip := func(why string) (gateOutput, bool) {
		return gateOutput{Gate: diag.GateResult{Name: spillGate, Status: diag.StatusSkipped, Summary: why}}, false
	}
	if m.Triage == "foreign_quarantine" {
		return skip("skipped (foreign_quarantine thin shell)")
	}
	if m.Memory != contract.MemoryPaged {
		return skip(fmt.Sprintf("memory is %q: no page space can spill", m.Memory))
	}
	if m.Spill != nil && m.Spill.Workload != "" {
		return gateOutput{}, true
	}
	kinds := spillContainerKinds(m)
	for _, k := range kinds {
		if slices.Contains(spillPagedKinds, k) {
			msg := fmt.Sprintf("The slice generates a %s container over a paged space but declares no spill workload (manifest \"spill\").", k)
			return gateOutput{
				Gate: diag.GateResult{Name: spillGate, Status: diag.StatusFail, Summary: "no spill workload"},
				Diags: []diag.Diagnostic{{
					Gate: spillGate, Tool: "tartarus", RuleID: spillRuleNoLoad, Severity: "error",
					File: contract.ManifestFilename, Message: msg,
					Hint: "Add a spill block: a workload driven by all|min and a fault plan, its generated min-cache and all-resident instances, and deps on the spill store (see core/t_pool).",
				}},
			}, false
		}
	}
	return skip("no paged container: the slice generates none and declares no spill workload")
}

// spillFaultFile finds the fault backend a spill dependency declares.
func spillFaultFile(sm *contract.Manifest) string {
	for _, d := range sm.ResolvedDeps {
		if d.Manifest != nil && d.Manifest.Spill != nil && d.Manifest.Spill.Fault != "" {
			return filepath.Join(d.Dir, filepath.Clean(d.Manifest.Spill.Fault))
		}
	}
	return ""
}

// spillBuild compiles and links one spill program on x86_64-gcc: the slice
// sources, the extra sources (the workload or a probe), every dependency of
// sm and, when faultFile is set, the fault backend, with the dependencies'
// t_os calls redirected to it (except core/t_os's own objects).
func spillBuild(ctx context.Context, sliceDir, workDir string, m, sm *contract.Manifest, extra []string, faultFile string) (string, gateOutput, bool) {
	lane := lanes.LaneX8664GCC
	incArgs := cIncludeRuntimeArgsForLane(sliceDir, sm, lane)
	if faultFile != "" {
		incArgs = append(incArgs, "-I"+filepath.Dir(faultFile))
	}
	cflags := append(append(cStdArgs(m), fpContractOff, "-Wall", "-Wextra", "-Werror", "-O2"), incArgs...)
	type unit struct {
		src    string
		rename bool
	}
	var units []unit
	own := append(sliceSourcePaths(sliceDir, m, lane), extra...)
	for _, s := range own {
		units = append(units, unit{src: s})
	}
	var depSrcs []string
	for _, d := range sm.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		one := &contract.Manifest{ResolvedDeps: []contract.ResolvedDep{d}}
		for _, s := range depSourcePaths(one, lane) {
			depSrcs = append(depSrcs, s)
			units = append(units, unit{src: s, rename: faultFile != "" && d.Manifest.Name != "t_os"})
		}
	}
	rt := append(rtMathSourcePath(sm), runtimeSourcePath(), runtimeAssertSourcePath())
	rt = append(rt, f64RuntimeFor(own, depSrcs)...)
	rt = append(rt, syncBackendInputs(sm, lane)...)
	if faultFile != "" {
		rt = append(rt, faultFile)
	}
	for _, s := range rt {
		units = append(units, unit{src: s})
	}
	fail := func(file, stderr, summary string) (string, gateOutput, bool) {
		ds := diag.ParseCompilerDiagnostics(spillGate, "gcc", stderr)
		if len(ds) == 0 {
			ds = []diag.Diagnostic{{Gate: spillGate, Tool: "gcc", RuleID: spillRuleCompile, Severity: "error",
				File: filepath.Base(file), Message: strings.TrimSpace(stderr)}}
		}
		return "", gateOutput{Gate: diag.GateResult{Name: spillGate, Status: diag.StatusFail, Summary: summary},
			Diags: ds, RunClass: diag.FaultCompile}, false
	}
	var objs []string
	for i, u := range units {
		obj := filepath.Join(workDir, fmt.Sprintf("spill-%d.o", i))
		res := runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", append(append([]string{}, cflags...), "-c", u.src, "-o", obj)...)
		if res.ExitCode != 0 {
			return fail(u.src, res.Stderr, "compile failed")
		}
		if u.rename {
			args := []string{}
			for _, r := range spillRedirects {
				args = append(args, "--redefine-sym", r[0]+"="+r[1])
			}
			if res := runCmd(ctx, CompileTimeout, nil, sliceDir, "objcopy", append(args, obj)...); res.ExitCode != 0 {
				return fail(u.src, res.Stderr, "fault redirection failed")
			}
		}
		objs = append(objs, obj)
	}
	asm := uniquePaths(append(append([]string{runtimeAsmPath("linux", "x86_64")}, cycleSourcePaths(lane)...), laneAsmPaths(sliceDir, sm, lane)...))
	for i, s := range asm {
		obj := filepath.Join(workDir, fmt.Sprintf("spill-asm%d.o", i))
		if res := runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", "-c", s, "-o", obj); res.ExitCode != 0 {
			return fail(s, res.Stderr, "assemble failed")
		}
		objs = append(objs, obj)
	}
	bin := filepath.Join(workDir, "spill")
	link := append(append([]string{}, objs...), "-o", bin)
	for _, fl := range incArgs {
		if fl == "-pthread" {
			link = append(link, fl)
		}
	}
	if res := runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", link...); res.ExitCode != 0 {
		return fail(bin, res.Stderr, "link failed")
	}
	return bin, gateOutput{}, true
}

// spillRun is one run of a spill program.
type spillRun struct {
	Name      string
	Args      []string
	Permanent bool
	Exit      int
	TimedOut  bool
	Lines     []string
	Hits      int
	Evictions int
	Paging    string
	Output    string
}

func spillNote(stdout, tag string) int {
	for line := range strings.Lines(stdout) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "T_SPILL:"+tag+"="); ok {
			n, err := strconv.Atoi(v)
			if err == nil {
				return n
			}
		}
	}
	return -1
}

func runSpillProgram(ctx context.Context, bin, dir, name string, permanent bool, args ...string) spillRun {
	res := runCmd(ctx, TestRunTimeout, nil, dir, bin, args...)
	out := res.Stdout
	if len(out) > 4000 {
		out = out[len(out)-4000:]
	}
	return spillRun{
		Name: name, Args: args, Permanent: permanent, Exit: res.ExitCode, TimedOut: res.TimedOut,
		Lines: ExtractDiffLines(res.Stdout), Hits: spillNote(res.Stdout, "hits"),
		Evictions: spillNote(res.Stdout, "evictions"), Paging: parsePagingState(res.Stdout),
		Output: strings.TrimSpace(out + "\n" + res.Stderr),
	}
}

// firstTraceDiff returns the index of the first differing line, or -1.
func firstTraceDiff(want, got []string) int {
	for i := 0; i < len(want) || i < len(got); i++ {
		if i >= len(want) || i >= len(got) || want[i] != got[i] {
			return i
		}
	}
	return -1
}

func traceLineAt(lines []string, i int) string {
	if i < len(lines) {
		return "`" + lines[i] + "`"
	}
	return "(end of trace)"
}

// judgeSpillRun returns what is wrong with run r against the baseline, or
// "". A divergence names the first differing T_DIFF line, also when the
// run then crashed or failed its check.
func judgeSpillRun(base []string, r spillRun) (rule, msg string) {
	ended := ""
	switch {
	case r.TimedOut:
		ended = fmt.Sprintf(" It then timed out after %s.", TestRunTimeout)
	case r.Exit != 0:
		ended = fmt.Sprintf(" It then exited %d (a failed invariant check or a crash). Output: %s", r.Exit, r.Output)
	}
	if !r.Permanent {
		if i := firstTraceDiff(base, r.Lines); i >= 0 {
			return spillRuleDiverge, fmt.Sprintf("%s diverges from the all-resident run at T_DIFF line %d: all-resident %s, %s %s.%s",
				r.Name, i+1, traceLineAt(base, i), r.Name, traceLineAt(r.Lines, i), ended)
		}
		if ended != "" {
			return spillRuleDiverge, fmt.Sprintf("%s matches the all-resident trace.%s", r.Name, ended)
		}
		return "", ""
	}
	at := slices.Index(r.Lines, "T_DIFF:fault=5")
	if at < 0 {
		i := firstTraceDiff(base, r.Lines)
		if i < 0 {
			return spillRuleDiverge, fmt.Sprintf("%s never returned T_PAGE_BACKEND_FAULT (no T_DIFF:fault=5 line) although its fault is permanent.%s", r.Name, ended)
		}
		return spillRuleDiverge, fmt.Sprintf("%s never returned T_PAGE_BACKEND_FAULT and diverges from the all-resident run at T_DIFF line %d: all-resident %s, %s %s.%s",
			r.Name, i+1, traceLineAt(base, i), r.Name, traceLineAt(r.Lines, i), ended)
	}
	if i := firstTraceDiff(base[:min(at, len(base))], r.Lines[:at]); i >= 0 {
		return spillRuleDiverge, fmt.Sprintf("%s diverges from the all-resident run before its fault, at T_DIFF line %d: all-resident %s, %s %s.%s",
			r.Name, i+1, traceLineAt(base, i), r.Name, traceLineAt(r.Lines, i), ended)
	}
	if rest := r.Lines[at+1:]; len(rest) != 1 || rest[0] != "T_DIFF:check=1" {
		return spillRuleDiverge, fmt.Sprintf("%s left the container inconsistent after its fault: the trace after fault=5 is %v, want [T_DIFF:check=1].%s", r.Name, rest, ended)
	}
	if ended != "" {
		return spillRuleDiverge, fmt.Sprintf("%s kept the container consistent after its fault.%s", r.Name, ended)
	}
	if r.Paging != "DEGRADED_RESIDENT_ONLY" {
		return spillRuleDiverge, fmt.Sprintf("%s reported paging state %q, want DEGRADED_RESIDENT_ONLY.", r.Name, r.Paging)
	}
	return "", ""
}

// RunSpill is the L4-spill gate (CP 7.19).
func RunSpill(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest) gateOutput {
	if out, ok := spillApplies(m); !ok {
		return out
	}
	start := time.Now()
	failOut := func(rule, summary string, msgs []string) gateOutput {
		o := gateOutput{Gate: diag.GateResult{Name: spillGate, Status: diag.StatusFail,
			DurationMs: time.Since(start).Milliseconds(), Summary: summary}, RunClass: diag.FaultTestFailure}
		for _, msg := range msgs {
			o.Diags = append(o.Diags, diag.Diagnostic{Gate: spillGate, Tool: "tartarus", RuleID: rule,
				Severity: "error", File: m.Spill.Workload, Message: msg})
		}
		return o
	}
	sm := contract.SpillManifest(m)
	fault := spillFaultFile(sm)
	if fault == "" {
		return failOut(spillRuleNoLoad, "no fault backend", []string{"No spill dependency declares a fault backend (spill.fault); add the spill store slice (core/t_spill) to spill.deps."})
	}
	workDir, err := os.MkdirTemp(tmpDir, "spill-*")
	if err != nil {
		return failOut(spillRuleCompile, err.Error(), []string{err.Error()})
	}
	var extra []string
	for _, s := range m.SpillSources() {
		extra = append(extra, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	bin, out, ok := spillBuild(ctx, sliceDir, workDir, m, sm, extra, fault)
	if !ok {
		out.Gate.DurationMs = time.Since(start).Milliseconds()
		return out
	}

	base := runSpillProgram(ctx, bin, workDir, "the all-resident run", false, "all")
	if base.TimedOut || base.Exit != 0 || len(base.Lines) == 0 || base.Lines[len(base.Lines)-1] != "T_DIFF:check=1" {
		return failOut(spillRuleDiverge, "all-resident run failed", []string{fmt.Sprintf("The all-resident run did not finish its workload and check (exit %d). Output: %s", base.Exit, base.Output)})
	}
	if base.Paging != "SPILL_ALLOWED" || base.Evictions != 0 {
		return failOut(spillRuleVacuous, "spill unavailable", []string{fmt.Sprintf("The all-resident run reported paging state %q and %d evictions; L4-spill needs SPILL_ALLOWED (see doctor doc-spill) and none.", base.Paging, base.Evictions)})
	}
	runs := []spillRun{runSpillProgram(ctx, bin, workDir, "the minimum-cache run", false, "min")}
	for _, k := range spillFaultKinds {
		runs = append(runs,
			runSpillProgram(ctx, bin, workDir, "the transient "+k+" run", false, "min", k, spillFaultNth, "transient"),
			runSpillProgram(ctx, bin, workDir, "the permanent "+k+" run", true, "min", k, spillFaultNth, "permanent"))
	}
	var diverge, vacuous []string
	for i, r := range runs {
		if rule, msg := judgeSpillRun(base.Lines, r); rule != "" {
			diverge = append(diverge, msg)
			continue
		}
		if i == 0 && r.Evictions <= 0 {
			vacuous = append(vacuous, "The minimum-cache run evicted no page, so nothing spilled.")
		}
		if i > 0 && r.Hits <= 0 {
			vacuous = append(vacuous, fmt.Sprintf("In %s the fault never fired.", r.Name))
		}
	}
	if len(diverge) > 0 {
		return failOut(spillRuleDiverge, fmt.Sprintf("%d of %d runs diverged", len(diverge), len(runs)), diverge)
	}
	if len(vacuous) > 0 {
		return failOut(spillRuleVacuous, "vacuous runs", vacuous)
	}
	return gateOutput{Gate: diag.GateResult{Name: spillGate, Status: diag.StatusPass, DurationMs: time.Since(start).Milliseconds(),
		Summary: fmt.Sprintf("%d runs match the all-resident trace (%d T_DIFF lines): minimum cache (%d evictions) and %d fault kinds, transient and permanent",
			len(runs), len(base.Lines), runs[0].Evictions, len(spillFaultKinds))}}
}

// spillProbeSlices are the core slices doc-spill builds its probe from,
// embedded in the binary (core/embed.go).
var spillProbeSlices = []string{"t_u64", "t_f64", "t_os", "t_page", "t_page_policy", "t_spill"}

const spillProbeC = `/* doc-spill probe (CP 7.19): one page through t_spill and t_os. */
#include "t_spill.h"

int main(void)
{
    static t_u8 page[192];
    static t_u8 back[192];
    t_spill_t s;
    t_bytes_t src = { page, 192U };
    t_bytes_mut_t dst = { back, 192U };
    t_u32 i;
    t_u32 ok = 0U;
    t_paging_state_t state = T_PAGE_POLICY_RESIDENT_ONLY;

    for (i = 0U; i < 192U; ++i) {
        page[i] = (t_u8)((i * 7U) + 1U);
    }
    if ((t_page_policy_init() == T_PAGE_OK) && (t_page_policy_probe(&state) == T_PAGE_OK) &&
        (state == T_PAGE_POLICY_SPILL_ALLOWED) && (t_spill_open(&s, 192U, 2U) == T_SPILL_OK)) {
        if ((t_spill_write_bytes(&s, 1U, src) == T_SPILL_OK) && (t_spill_read_bytes(&s, 1U, dst) == T_SPILL_OK)) {
            ok = 1U;
            for (i = 0U; i < 192U; ++i) {
                if (back[i] != page[i]) {
                    ok = 0U;
                }
            }
        }
        if (t_spill_close(&s) != T_SPILL_OK) {
            ok = 0U;
        }
        t_page_policy_destroy();
    }
    t_emit_u32("probe", ok);
    return (ok == 1U) ? 0 : 1;
}
`

// runDoctorSpill is doc-spill: in the sandbox, create an anonymous
// temporary file through t_os, write one page and read it back through the
// spill store, built exactly as L4-spill builds a workload.
func runDoctorSpill(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	start := time.Now()
	fail := func(msg string) diag.GateResult {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Gate: spillDoctorGate, Tool: "tartarus",
			RuleID: "T-DOCTOR-SPILL", Severity: "error", Message: msg})
		return diag.GateResult{Name: spillDoctorGate, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "spill probe failed"}
	}
	root := filepath.Join(tmpDir, "spillprobe")
	for _, s := range spillProbeSlices {
		sub, err := fs.Sub(core.SpillProbeFS, s)
		if err != nil {
			return fail(err.Error())
		}
		if err := os.CopyFS(filepath.Join(root, s), sub); err != nil {
			return fail(err.Error())
		}
	}
	probeDir := filepath.Join(root, "doc_spill")
	if err := os.MkdirAll(probeDir, 0o755); err != nil {
		return fail(err.Error())
	}
	probe := filepath.Join(probeDir, "doc_spill.c")
	if err := os.WriteFile(probe, []byte(spillProbeC), 0o644); err != nil {
		return fail(err.Error())
	}
	m := &contract.Manifest{SchemaVersion: contract.ManifestSchemaV2, Name: "doc_spill", Mode: contract.ModeGreenfield,
		Triage: "tartarus_core", Env: "freestanding", Concurrency: "pure", Memory: contract.MemoryPaged,
		Compliance: contract.CompliancePortable, Deps: []string{"../t_spill"}}
	deps, err := contract.ResolveDeps(probeDir, m)
	if err != nil {
		return fail("resolve the embedded slices: " + err.Error())
	}
	m.ResolvedDeps = deps
	bin, out, ok := spillBuild(ctx, probeDir, probeDir, m, m, []string{probe}, "")
	if !ok {
		var msgs []string
		for _, d := range out.Diags {
			msgs = append(msgs, d.Message)
		}
		return fail(out.Gate.Summary + ": " + strings.Join(msgs, "; "))
	}
	res := runCmd(ctx, TestRunTimeout, nil, probeDir, bin)
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "T_DIFF:probe=1") {
		return fail(fmt.Sprintf("exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stdout+"\n"+res.Stderr)))
	}
	state := parsePagingState(res.Stdout)
	return diag.GateResult{Name: spillDoctorGate, Status: diag.StatusPass, DurationMs: time.Since(start).Milliseconds(),
		Summary: fmt.Sprintf("anonymous temporary file: one 192-byte page written and read back through t_spill and t_os (x86_64-gcc); probe state %s", state)}
}
