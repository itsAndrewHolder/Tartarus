package gates

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
)

// RunVerify batches Layers 1, 2 (DOS), 3 (SPARC), 4 (Linux + Windows LLP64),
// and 5 (CBMC) concurrently inside the sandboxed container, then diffs cross-arch traces.
func RunVerify(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	return RunVerifyInvocations(ctx, sliceDir, m, nil).Report
}

func optionalInvocation(out gateOutput, ran bool) VerifyInvocation {
	if !ran {
		return VerifyInvocation{}
	}
	return VerifyInvocation{Gates: []diag.GateResult{out.Gate}, Diags: out.Diags}
}

// NoFormalSummary is L5-cbmc's summary under check --no-formal (CP 7.12a).
const NoFormalSummary = "deferred (--no-formal): not a pass"

// deferredProof is the plan of L5-cbmc under check --no-formal.
var deferredProof = openPlan(NoFormalSummary)

// VerifyOptions changes what a verify run does.
type VerifyOptions struct {
	// NoFormal defers L5-cbmc (check --no-formal): the gate is skipped as
	// deferred, its invocation is never cached or replayed, and the report
	// never passes.
	NoFormal bool
	// LaneProfile (check --lane-profile, CP 7.13, tests only) overrides the
	// posix lanes' os_decl.<fn> facts for this run: selectionLane applies
	// it, so every gate builds the thunk version of each function it marks
	// thunk. Such a run is never cached or replayed.
	LaneProfile map[string]string
	// Proofs (CP 7.17a) is the host's proof records for this slice and
	// image; nil runs every L5 program cold.
	Proofs *ProofSession
	// Execs (CP 8.21e) is the host's program runs for this slice; nil runs
	// every program.
	Execs *ExecSession
	// LintTool (CP 9.13e) is the content of the image's tartarus-lint, as the
	// host read it. With it, each narrowed invocation runs confined to the
	// files its key names; without it none is narrowed.
	LintTool string
	// adopted: the slice is a unit of an adopted project, made for this run.
	// It has no lock, so there is none to check.
	adopted bool
	// part limits the run to what one gate needs (RunVerifyOnly); nil runs
	// every invocation. Such a run is never cached or replayed.
	part *verifyPart
}

// gateFilter (CP 9.13b) says which of a layer's gates to run; nil is all.
type gateFilter func(gate string) bool

func (f gateFilter) wants(gate string) bool { return f == nil || f(gate) }

func onlyGate(gate string) gateFilter {
	return func(g string) bool { return g == gate }
}

// verifyPart is what the full verify runs for one gate that is built from
// other gates' artifacts: the invocations, and which gates of Layer 4.
type verifyPart struct {
	calls  []int
	layer4 gateFilter
	// sizeAlone: only L4-size is wanted, so no lane runs what it measured.
	sizeAlone bool
}

// RunInvocation runs one invocation of the gate registry and nothing around it
// (runner verify --invocation, tests only: TestImageTrace traces the files each
// one opens). The result never reaches the host's cache.
func RunInvocation(ctx context.Context, sliceDir string, m *contract.Manifest, name string) (VerifyInvocation, error) {
	i := slices.Index(verifyInvocationNames[:], name)
	if i < 0 {
		return VerifyInvocation{}, fmt.Errorf("unknown verify invocation %q (one of %s)", name, strings.Join(verifyInvocationNames[:], ", "))
	}
	args := invocationArgs{sliceDir: sliceDir, lockedDir: sliceDir, m: m, original: m, compliance: m.EffectiveCompliance()}
	if _, narrowed := invocationReads[name]; !narrowed || usesNativeStaging(name) {
		var done func()
		var err error
		ctx, args, done, err = prepareVerify(ctx, sliceDir, m, VerifyOptions{})
		defer done()
		if err != nil {
			return VerifyInvocation{}, err
		}
	}
	v, _, _ := runInvocation(ctx, name, verifyInvocationCalls[i], args, VerifyInvocation{}, false, false)
	return v, nil
}

// verifyPartFor returns the part L4-size (every lane that measures its
// binary) or L4-diff-exec (every lane that records a trace) is built from.
// The Layer 4 side reads the tables the runs themselves use.
func verifyPartFor(gate string, m *contract.Manifest) *verifyPart {
	if gate == sizeGate {
		return &verifyPart{
			calls: []int{cacheLayer2, cacheLayer3, cacheLayer3SPARC64, cacheLayer4},
			layer4: func(g string) bool {
				_, native := nativeSizeLanes[g]
				return native || g == lanes.GateWinLLP64
			},
			sizeAlone: true,
		}
	}
	traced := map[string]bool{}
	for _, p := range layer4ProfilesFor(m) {
		traced[p.Gate] = p.RecordTrace
	}
	return &verifyPart{
		calls:  []int{cacheLayer2, cacheLayer3, cacheLayer3Kernel, cacheLayer3SPARC64, cacheLayer4},
		layer4: func(g string) bool { return traced[g] },
	}
}

func (p *verifyPart) wants(invocation int) bool {
	return p == nil || slices.Contains(p.calls, invocation)
}

// RunVerifyInvocations replays eligible layer outputs and runs missing layers.
func RunVerifyInvocations(ctx context.Context, sliceDir string, m *contract.Manifest, inputs VerifyInvocations) VerifyCacheResponse {
	return RunVerifyInvocationsWith(ctx, sliceDir, m, inputs, VerifyOptions{})
}

// invocationArgs is what every verify invocation reads: the staged slice
// (sliceDir, m), the locked one (lockedDir, original) and the options.
type invocationArgs struct {
	sliceDir, lockedDir string
	m, original         *contract.Manifest
	compliance          string
	opts                VerifyOptions
	// nativeLint digests tartarus-lint's answers the staged slice was built
	// from (CP 9.13e; "" when they were not recorded).
	nativeLint string
}

type invocationCall func(context.Context, invocationArgs, *sizeRun) VerifyInvocation

// verifyInvocationCalls is the gate registry (CP 7.19e): each cached verify
// invocation's entry function, keyed like verifyInvocationNames. The closure
// generator (internal/gates/closuregen) reads both literals and keys each
// invocation's cache entries on the code its entry function reaches; keep
// every entry a named function.
var verifyInvocationCalls = [...]invocationCall{
	cacheCoreLock:      invokeCoreLock,
	cacheExecOracle:    invokeExecOracle,
	cacheLayer1Tools:   invokeLayer1Tools,
	cacheLayer1:        invokeLayer1,
	cacheLayer2:        invokeLayer2,
	cacheLayer3:        invokeLayer3,
	cacheLayer3Kernel:  invokeLayer3Kernel,
	cacheLayer3SPARC64: invokeLayer3SPARC64,
	cacheLayer4:        invokeLayer4,
	cacheLayer5:        invokeLayer5,
}

func invokeCoreLock(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	out, ran := VerifyLockIntegrityWithCore(ctx, a.lockedDir)
	return optionalInvocation(out, ran)
}

func invokeExecOracle(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	out, ran := RunExecOracle(ctx, a.sliceDir, a.m)
	return optionalInvocation(out, ran)
}

func invokeLayer1Tools(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	return runLayer1Tools(ctx, a.lockedDir, a.original)
}

func invokeLayer1(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	return runLayer1Lint(ctx, a.lockedDir, a.original, false)
}

func invokeLayer2(ctx context.Context, a invocationArgs, sizes *sizeRun) VerifyInvocation {
	out, traces := runLayer2DOSBoth(ctx, a.sliceDir, a.m, sizes)
	return laneInvocation(a, out, traces, func(dir string, m *contract.Manifest) (gateOutput, []TraceResult) {
		return runLayer2DOSBoth(ctx, dir, m, nil)
	})
}

func invokeLayer3(ctx context.Context, a invocationArgs, sizes *sizeRun) VerifyInvocation {
	out, traces := RunLayer3SPARC(ctx, a.sliceDir, a.m, sizes)
	return laneInvocation(a, out, traces, func(dir string, m *contract.Manifest) (gateOutput, []TraceResult) {
		return RunLayer3SPARC(ctx, dir, m, nil)
	})
}

func invokeLayer3Kernel(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	out, traces := RunLayer3Kernel(ctx, a.sliceDir, a.m)
	return laneInvocation(a, out, traces, func(dir string, m *contract.Manifest) (gateOutput, []TraceResult) {
		return RunLayer3Kernel(ctx, dir, m)
	})
}

func invokeLayer3SPARC64(ctx context.Context, a invocationArgs, sizes *sizeRun) VerifyInvocation {
	out, traces := RunLayer3SPARC64(ctx, a.sliceDir, a.m, sizes)
	return laneInvocation(a, out, traces, func(dir string, m *contract.Manifest) (gateOutput, []TraceResult) {
		return RunLayer3SPARC64(ctx, dir, m, nil)
	})
}

func invokeLayer4(ctx context.Context, a invocationArgs, sizes *sizeRun) VerifyInvocation {
	var want gateFilter
	if a.opts.part != nil {
		want = a.opts.part.layer4
	}
	return layer4Invocation(ctx, a, sizes, want)
}

func layer4Invocation(ctx context.Context, a invocationArgs, sizes *sizeRun, want gateFilter) VerifyInvocation {
	gs, ds, traces := runLayer4(ctx, a.sliceDir, a.m, sizes, want)
	v := withFrames(a, VerifyInvocation{Gates: gs, Diags: ds, Traces: traces}, func(dir string, m *contract.Manifest, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
		return runLayer4(ctx, dir, m, nil, want)
	})
	if i := slices.IndexFunc(v.Gates, func(g diag.GateResult) bool { return g.Name == "L4-gcc-O2" }); i >= 0 {
		v.Gates[i].Notes = append(v.Gates[i].Notes, framesNoLaneRuns(a.sliceDir, a.m)...)
	}
	return v
}

// laneInvocation is the answer of an invocation that is one lane gate, with what the
// lane says of the frames of the slice's assembly (CP 9.14a).
func laneInvocation(a invocationArgs, out gateOutput, traces []TraceResult, again func(string, *contract.Manifest) (gateOutput, []TraceResult)) VerifyInvocation {
	v := optionalInvocation(out, true)
	v.Traces = traces
	return withFrames(a, v, func(dir string, m *contract.Manifest, _ gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
		out, traces := again(dir, m)
		return []diag.GateResult{out.Gate}, out.Diags, traces
	})
}

func invokeLayer5(ctx context.Context, a invocationArgs, _ *sizeRun) VerifyInvocation {
	if a.opts.NoFormal {
		out := functionProofs(ctx, a.lockedDir, a.original, nil, deferredProof.concluded(proofGate, nil))
		return VerifyInvocation{Gates: []diag.GateResult{out.Gate}, Diags: out.Diags, Deferred: true}
	}
	gs, ds := RunLayer5(ctx, a.lockedDir, a.original)
	return VerifyInvocation{Gates: gs, Diags: ds}
}

// prepareVerify applies the lane profile, the proof session and the staged
// assertions every invocation then reads (CP 7.19e: a shared root of every
// gate's code key). restore is never nil.
//
//tartarus:closure shared
func prepareVerify(ctx context.Context, sliceDir string, m *contract.Manifest, opts VerifyOptions) (context.Context, invocationArgs, func(), error) {
	restore := func() {}
	if len(opts.LaneProfile) > 0 {
		r, err := SetLaneProfile(opts.LaneProfile)
		if err != nil {
			return ctx, invocationArgs{}, restore, err
		}
		restore = r
	}
	lockedDir, original := sliceDir, m
	ctx = withProofSession(ctx, opts.Proofs)
	ctx = withExecSession(ctx, opts.Execs)
	var lint *linttool.Log
	if opts.LintTool != "" {
		// Without Landlock no invocation is narrowed (confineInvocation).
		lint, _ = nativeLintLog()
	}
	staged, sm, cleanup, err := stageAssertions(linttool.With(ctx, lint, nativeTopic), sliceDir, m)
	if err != nil {
		return ctx, invocationArgs{}, restore, err
	}
	return ctx, invocationArgs{sliceDir: staged, lockedDir: lockedDir, m: sm, original: original, compliance: sm.EffectiveCompliance(), opts: opts, nativeLint: lint.Answers()[nativeTopic]},
		func() { cleanup(); restore() }, nil
}

// otherNativeAnswer reports that this run's native staging got another answer
// than the stored result was built from. The same tartarus-lint on the same
// files cannot do that; if it does, the stored result is not trusted.
func otherNativeAnswer(name string, a invocationArgs, l LintUse) bool {
	return usesNativeStaging(name) && a.nativeLint != "" && l.Answers[nativeTopic] != a.nativeLint
}

// runInvocation replays a cacheable input or runs the invocation, noting an
// interrupted tool and the size probes it took (a shared root, CP 7.19e). An
// input that used another tartarus-lint is replayed when the present one gives
// the same answers (CP 9.13e); renewed says that its record changed, so the
// host stores it again.
//
//tartarus:closure shared
func runInvocation(ctx context.Context, name string, call invocationCall, a invocationArgs, cached VerifyInvocation, haveCached, noFormalL5 bool) (v VerifyInvocation, hit, renewed bool) {
	if haveCached && cached.cacheable() && !noFormalL5 {
		if cached.Lint == nil || cached.Lint.Tool == a.opts.LintTool && !otherNativeAnswer(name, a, *cached.Lint) {
			return cached, true, false
		}
		if stillAnswered(ctx, name, a, *cached.Lint) {
			cached.Lint = &LintUse{Tool: a.opts.LintTool, Answers: cached.Lint.Answers}
			return cached, true, true
		}
	}
	if _, narrowed := invocationReads[name]; narrowed && !usesNativeStaging(name) {
		// These read the slice as it is. They are not given the staged tree,
		// whose answers from tartarus-lint they do not record.
		a.sliceDir, a.m = a.lockedDir, a.original
	}
	sizes := &sizeRun{budget: a.m.SizeBudget, alone: a.opts.part != nil && a.opts.part.sizeAlone}
	callCtx, interrupted := trackCacheInterruption(ctx)
	callCtx, lint, confined := confineInvocation(callCtx, name, a)
	v = call(callCtx, a, sizes)
	v.Interrupted = interrupted.Load()
	sizes.sort()
	v.Sizes, v.SizeDiags = sizes.sizes, sizes.diags
	v.Confined, v.Lint = confined, lintUse(name, a, lint)
	return v, false, false
}

// RunVerifyInvocationsWith is RunVerifyInvocations with options.
func RunVerifyInvocationsWith(ctx context.Context, sliceDir string, m *contract.Manifest, inputs VerifyInvocations, opts VerifyOptions) VerifyCacheResponse {
	lockedDir, original := sliceDir, m
	ctx, args, done, err := prepareVerify(ctx, sliceDir, m, opts)
	defer done()
	if err != nil {
		return VerifyCacheResponse{Report: openCodeVerifyFailure(ctx, lockedDir, original, err), Uncacheable: true}
	}
	sliceDir, m = args.sliceDir, args.m
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		AssertSites: m.AssertSites,
		Gates:       make([]diag.GateResult, 0, 20),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	compliance := args.compliance
	results := make([]VerifyInvocation, len(verifyInvocationCalls))
	hits := make([]bool, len(verifyInvocationCalls))
	renewed := make([]bool, len(verifyInvocationCalls))
	var wg sync.WaitGroup
	for i, call := range verifyInvocationCalls {
		if !opts.part.wants(i) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := verifyInvocationNames[i]
			cached, ok := inputs[name]
			results[i], hits[i], renewed[i] = runInvocation(ctx, name, call, args, cached, ok, opts.NoFormal && i == cacheLayer5)
		}()
	}
	wg.Wait()

	// CP 8.21e: a program run is stored once its gate passed; a gate whose
	// programs replayed a stored run says so.
	if opts.Execs != nil {
		passed := map[string]bool{}
		for i, result := range results {
			for j, gate := range result.Gates {
				if !hits[i] {
					passed[gate.Name] = gate.Status == diag.StatusPass
					if note := opts.Execs.ReuseNote(gate.Name); note != "" {
						results[i].Gates[j].Notes = append(results[i].Gates[j].Notes, note)
					}
				}
			}
		}
		opts.Execs.Commit(func(gate string) bool { return passed[gate] })
	}

	sizes := &sizeRun{budget: m.SizeBudget}
	var allTraces []TraceResult
	for _, i := range []int{cacheLayer4, cacheLayer2, cacheLayer3, cacheLayer3Kernel, cacheLayer3SPARC64} {
		allTraces = append(allTraces, results[i].Traces...)
		sizes.sizes = append(sizes.sizes, results[i].Sizes...)
		sizes.diags = append(sizes.diags, results[i].SizeDiags...)
	}

	reportCtx, reportInterrupted := trackCacheInterruption(ctx)
	// CP 9.13i: a part runs no Layer 1, no proof and no exec oracle, so it is
	// held to its own gate alone (RunVerifyOnly).
	plans := PlansFor(lockedDir, original, sdkPresent())
	if opts.NoFormal {
		plans[proofGate] = deferredProof
	}
	if opts.adopted {
		delete(plans, coreLockGate)
	}
	lane := failedLanes(results)
	diffOut := plans[diffGate].concluded(diffGate, func() gateOutput {
		return compareRuns(sliceDir, m, allTraces, lane)
	})

	for i, result := range results {
		if i == cacheLayer5 {
			sizeOut := sizes.result(plans[sizeGate], lane)
			rep.Gates = append(rep.Gates, sizeOut.Gate, diffOut.Gate)
			rep.Diagnostics = append(rep.Diagnostics, sizeOut.Diags...)
		}
		for _, gate := range result.Gates {
			if hits[i] {
				// The result may be stored again (renewed): its notes stay
				// as they are.
				gate.Notes = slices.Clone(gate.Notes)
				markCached(&gate)
			}
			rep.Gates = append(rep.Gates, gate)
		}
		rep.Diagnostics = append(rep.Diagnostics, result.Diags...)
		if i == cacheLayer3 && contract.IsCxxTier(compliance) {
			other := "L3-sparc-user"
			if result.Gates[0].Name == other {
				other = "L3-sparc-leon3"
			}
			rep.Gates = append(rep.Gates, plans[other].concluded(other, nil).Gate)
		}
	}
	rep.Diagnostics = append(rep.Diagnostics, diffOut.Diags...)
	rep.LockOrder = results[cacheLayer1].LockOrder
	rep.Stack = results[cacheLayer1].Stack

	if isGNUTier(compliance) {
		addGNUInventory(&rep, sliceDir, m)
	}

	if opts.part != nil {
		plans = nil
	}
	judge(&rep, compliance, plans)

	rep.PagingState = pagingState(allTraces)
	applyFloorAndClaim(&rep, m)
	if opts.NoFormal && rep.Status == diag.StatusPass {
		rep.Status = diag.StatusSkipped
	}
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(reportCtx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))

	if len(opts.LaneProfile) > 0 {
		rep.LaneProfile = EncodeLaneProfile(opts.LaneProfile)
	}
	diag.SortAndDedupe(&rep)
	response := VerifyCacheResponse{Report: rep, Uncacheable: reportInterrupted.Load() || len(opts.LaneProfile) > 0}
	if inputs != nil {
		response.Invocations = make(VerifyInvocations)
		for i, result := range results {
			response.Uncacheable = response.Uncacheable || result.Interrupted || len(result.Gates) > 0 && !result.cacheable()
			if (!hits[i] || renewed[i]) && result.cacheable() {
				response.Invocations[verifyInvocationNames[i]] = result
			}
			if !hits[i] && result.Lint != nil {
				if response.LintUses == nil {
					response.LintUses = map[string]LintUse{}
				}
				response.LintUses[verifyInvocationNames[i]] = *result.Lint
			}
		}
	}
	response.ProofRecords, response.ProofHits = opts.Proofs.Results()
	response.ExecRecords, response.ExecHits, response.Audits = opts.Execs.Results()
	response.Audits = append(response.Audits, opts.Proofs.Audits()...)
	return response
}

// failedLanes says how the lanes failed, for a gate that is built from what
// they leave: it then names the reason beside the run that is missing.
func failedLanes(results []VerifyInvocation) []string {
	var out []string
	for _, i := range []int{cacheLayer2, cacheLayer3, cacheLayer3SPARC64, cacheLayer3Kernel, cacheLayer4} {
		for _, g := range results[i].Gates {
			if g.Status != diag.StatusFail || g.Summary == measuredSummary {
				continue
			}
			why := g.Name + " failed: " + g.Summary
			if at := slices.IndexFunc(results[i].Diags, func(d diag.Diagnostic) bool { return d.Gate == g.Name }); at >= 0 {
				why += " (" + firstLine(results[i].Diags[at].Message) + ")"
			}
			out = append(out, why)
		}
	}
	return out
}

// compareRuns is L4-diff-exec: the runs of this check, and the events of the
// legacy program that a brownfield slice's lock holds.
func compareRuns(sliceDir string, m *contract.Manifest, traces []TraceResult, failed []string) gateOutput {
	lf, lockErr := contract.LoadLock(sliceDir)
	if lockErr == nil && len(lf.OracleDiffLines) > 0 {
		traces = append(traces, TraceResult{Gate: oracleTraceGate, Arch: oracleTraceArch, Ran: true, DiffLines: lf.OracleDiffLines})
	}
	out := RunDiffExec(traces, emittingPrograms(sliceDir, m))
	out.hints = failed
	if lockErr == nil && m.Mode == contract.ModeBrownfield && len(lf.OracleDiffLines) == 0 {
		// CP 9.13h: locked before Layer 0 refused a silent baseline.
		out.Gate.Status, out.Gate.Summary = diag.StatusFail, "the lock holds no event of the legacy program"
		out.Diags = append(out.Diags, diag.Diagnostic{
			Gate: diffGate, Tool: "tartarus-diff", RuleID: accountRule, Severity: "error",
			Message: "The lock of this brownfield slice holds no T_DIFF event of the legacy program, so the rewrite is compared with nothing.",
			Hint:    silentBaselineHint + " Then run the contract phase again.",
		})
	}
	return out
}

// addGNUInventory runs L1-gnu-inventory and sets the claim it decides (U7).
func addGNUInventory(rep *diag.Report, sliceDir string, m *contract.Manifest) {
	var inv []diag.GNUInventoryEntry
	invOut := newAccount(gnuInventoryGate, sliceDir, layer1Plans(sliceDir, m, sdkPresent(), false)[gnuInventoryGate]).result(func(a *account) (v verdict) {
		v, inv = runL1GNUInventory(a, m)
		return v
	})
	rep.Gates = append(rep.Gates, invOut.Gate)
	rep.Diagnostics = append(rep.Diagnostics, invOut.Diags...)
	if len(inv) > 0 {
		rep.GNUInventory = inv
		kinds := make([]string, 0, len(inv))
		for _, e := range inv {
			kinds = append(kinds, e.Kind)
		}
		rep.Claim = "none (uses GNU extensions: " + strings.Join(kinds, ", ") + ")"
	} else {
		rep.Claim = "MISRA C:2025"
	}
}

// judge applies the tier matrix to a report's gates and findings and sets its
// status. A full verify and `--only` share it, so they give one verdict.
func judge(rep *diag.Report, compliance string, plans map[string]gatePlan) {
	requireAccounts(rep, plans)
	// CP 3.2 step 5: the tier x gate matrix decides what runs. Portable slices
	// (the default) are untouched: nothing is skipped, no finding is softened.
	if compliance != contract.CompliancePortable {
		rep.Gates, rep.Diagnostics = applyTierMatrix(compliance, rep.Gates, rep.Diagnostics)
	}
	rep.NotRun = notRun(rep.Gates, plans)

	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
			break
		}
	}
	if compliance == contract.CompliancePortable {
		if slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return !isNonBlockingThreadInfo(d) }) {
			rep.Status = diag.StatusFail
		}
	} else if hasErrorDiagnostic(rep.Diagnostics) {
		// Advisory findings were downgraded to warnings; only errors fail.
		rep.Status = diag.StatusFail
	}
}

// notRun lists what the slice has for a gate that the gate could not look at,
// for the top of the report (CP 9.13i). A gate that does not apply to the slice
// or its tier is not in it.
func notRun(gs []diag.GateResult, plans map[string]gatePlan) []diag.NotRun {
	var out []diag.NotRun
	for _, g := range gs {
		plan := plans[g.Name]
		for _, why := range plan.unmet {
			out = append(out, diag.NotRun{Gate: g.Name, Reason: why})
		}
		if plan.excused(g) {
			out = append(out, diag.NotRun{Gate: g.Name, Reason: g.Summary})
		}
	}
	return out
}

// RunVerifyFast runs only Layer 1 static/AST/MISRA checks for rapid agent feedback
// before running the full hardware/sanitizer/CBMC verification suite.
func RunVerifyFast(ctx context.Context, sliceDir string, m *contract.Manifest, assertFixes bool) diag.Report {
	return runVerifyFast(ctx, sliceDir, m, assertFixes, nil, "").Report
}

// RunVerifyFastWith is RunVerifyFast over the gate cache (CP 8.21d). Its Layer
// 1 is the full verify's layer1 invocation: invokeLayer1 runs the same
// runLayer1 on the same unstaged tree and manifest (assertFixes off), so a
// clean cached layer1 invocation is replayed, and a clean new one is returned
// for the host to store under the same key. The report itself is never
// stored (a preview).
//
// lintTool is VerifyOptions.LintTool: a stored result needs a confined run.
func RunVerifyFastWith(ctx context.Context, sliceDir string, m *contract.Manifest, inputs VerifyInvocations, lintTool string) VerifyCacheResponse {
	return runVerifyFast(ctx, sliceDir, m, false, inputs, lintTool)
}

func runVerifyFast(ctx context.Context, sliceDir string, m *contract.Manifest, assertFixes bool, inputs VerifyInvocations, lintTool string) VerifyCacheResponse {
	// Uncacheable is what keeps the fast report out of the cache: stored, it
	// would replay L1 without running it. Only the clean halves of Layer 1
	// below are ever stored.
	response := VerifyCacheResponse{Uncacheable: true}
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		AssertSites: m.AssertSites,
		Gates:       make([]diag.GateResult, 0, 6),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	var halves [2]VerifyInvocation
	var ran [2]bool
	var wg sync.WaitGroup
	for i, id := range []int{cacheLayer1Tools, cacheLayer1} {
		name := verifyInvocationNames[id]
		if cached, ok := inputs[name]; ok && cached.cacheable() {
			halves[i] = cached
			halves[i].Gates = slices.Clone(cached.Gates)
			for j := range halves[i].Gates {
				markCached(&halves[i].Gates[j])
			}
			continue
		}
		ran[i] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			callCtx, interrupted := trackCacheInterruption(ctx)
			callCtx, _, confined := confineInvocation(callCtx, name, invocationArgs{opts: VerifyOptions{LintTool: lintTool}})
			if id == cacheLayer1Tools {
				halves[i] = runLayer1Tools(callCtx, sliceDir, m)
			} else {
				halves[i] = runLayer1Lint(callCtx, sliceDir, m, assertFixes)
			}
			halves[i].Interrupted, halves[i].Confined = interrupted.Load(), confined
		}()
	}
	wg.Wait()
	if inputs != nil {
		response.Invocations = VerifyInvocations{}
		for i, id := range []int{cacheLayer1Tools, cacheLayer1} {
			if ran[i] && halves[i].cacheable() {
				response.Invocations[verifyInvocationNames[id]] = halves[i]
			}
		}
	}
	var l1Diags []diag.Diagnostic
	for _, half := range halves {
		rep.Gates = append(rep.Gates, half.Gates...)
		l1Diags = append(l1Diags, half.Diags...)
		if half.LockOrder != nil {
			rep.LockOrder = half.LockOrder
		}
		if half.Stack != nil {
			rep.Stack = half.Stack
		}
	}
	plans := layer1Plans(sliceDir, m, sdkPresent(), assertFixes)
	delete(plans, gnuInventoryGate) // the full check makes it, with the claim
	const fast = "L0-fast-mode"
	plans[fast] = planOf(nil, "a notice about this command: it looks at no file")
	rep.Gates = append(rep.Gates, plans[fast].concluded(fast, func() gateOutput {
		return gateOutput{Gate: diag.GateResult{Name: fast, Status: statusRan, Summary: "fast L1 pre-flight only; run full --phase verify before sign-off"}}
	}).Gate)
	rep.Diagnostics = append(rep.Diagnostics, l1Diags...)
	requireAccounts(&rep, plans)
	rep.NotRun = append(notRun(rep.Gates, plans), diag.NotRun{Gate: fast, Reason: "Layers 2 to 5 did not run"})

	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
			break
		}
	}
	if slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity != "note" && !isNonBlockingThreadInfo(d) }) {
		rep.Status = diag.StatusFail
	}

	applyFloorAndClaim(&rep, m)
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(ctx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))

	diag.SortAndDedupe(&rep)
	response.Report = rep
	return response
}

// VerifyGateNames lists the gates `check --phase verify --only <gate>` can
// rerun (CP 1.7). L4-gcc-* and L4-clang-* compile gates are also accepted by
// prefix (see IsVerifyGate).
var VerifyGateNames = []string{
	"L0-core-lock-verify", "L0-exec-oracle",
	asmGate, "L1-c23-forward", "L1-clang", "L1-clang-tidy", "L1-cppcheck-misra", "L1-gcc", "L1-gnu-inventory", "L1-no-suppress", "L1-quarantine-shell", "L1-stamp-justified", "L1-tartarus-lint",
	"L2-dos",
	kernelGate, "L3-sparc-leon3", "L3-sparc-user", sparc64UserGate,
	"L4-setup", "L4-asan-ubsan", asmCheckGate, "L4-coverage", "L4-diff-exec", "L4-msan", "L4-musl", "L4-negprobe", "L4-size", spillGate, "L4-tsan", "L4-tysan", "L4-win-llp64",
	"L5-cbmc",
}

// IsVerifyGate reports whether gate can be rerun alone with --only.
func IsVerifyGate(gate string) bool {
	for _, g := range VerifyGateNames {
		if g == gate {
			return true
		}
	}
	return strings.HasPrefix(gate, "L4-gcc-") || strings.HasPrefix(gate, "L4-clang-")
}

// gateNotForSliceReason is what `--only <gate>` says of a gate the slice does
// not have. scripts/preflight-slices.sh matches its start (TestPreflightL3Gates).
const gateNotForSliceReason = "gate does not run for this slice (its env, triage or toolchain excludes it)"

// RunVerifyOnly (CP 1.7) reruns one verify gate and keeps that gate, its
// layer's setup gate and their diagnostics. It never touches the lock, state
// or ratchet. CP 9.13b: it runs only what the gate needs. Every L1 and L4
// gate stands alone; L4-diff-exec and L4-size are built from the L2, L3 and
// L4 runs that record a trace or a size, so they run those (verifyPartFor)
// and no Layer 1, no proof and no other L4 gate; an L3 gate the slice has no
// lane for runs nothing. It used to run the whole layer, or for the last two
// the whole verify, and drop the rest.
func RunVerifyOnly(ctx context.Context, sliceDir string, m *contract.Manifest, gate string) diag.Report {
	compliance := m.EffectiveCompliance()
	if compliance != contract.CompliancePortable && Classify(gate, compliance).Mode == ModeSkip {
		// The full verify never runs this gate for this tier (CP 9.13c).
		return onlyReport(ctx, sliceDir, m, gate, []diag.GateResult{{Name: gate}}, nil, nil, nil)
	}
	if strings.HasPrefix(gate, "L2-") || strings.HasPrefix(gate, "L3-") ||
		(strings.HasPrefix(gate, "L4-") && gate != "L4-diff-exec" && gate != sizeGate) {
		dir, staged, cleanup, err := stageAssertions(ctx, sliceDir, m)
		if err != nil {
			return openCodeFailure(diag.PhaseVerify, m.Name, err)
		}
		defer cleanup()
		sliceDir, m = dir, staged
	}
	var gs []diag.GateResult
	var ds []diag.Diagnostic
	var lo *diag.LockOrderReport
	var sr *diag.StackReport
	alone := invocationArgs{sliceDir: sliceDir, m: m}
	var lane VerifyInvocation
	switch {
	case gate == "L0-core-lock-verify":
		if out, ran := VerifyLockIntegrityWithCore(ctx, sliceDir); ran {
			gs, ds = []diag.GateResult{out.Gate}, out.Diags
		}
	case gate == "L0-exec-oracle":
		if out, ran := RunExecOracle(ctx, sliceDir, m); ran {
			gs, ds = []diag.GateResult{out.Gate}, out.Diags
		}
	case gate == "L4-diff-exec" || gate == sizeGate:
		full := RunVerifyInvocationsWith(ctx, sliceDir, m, nil, VerifyOptions{part: verifyPartFor(gate, m)}).Report
		if !slices.ContainsFunc(full.Gates, func(g diag.GateResult) bool { return g.Name == gate }) {
			// The assertions could not be staged, so no lane ran: that
			// failure is the result, not a skipped gate.
			return full
		}
		gs, ds = full.Gates, full.Diagnostics
	case strings.HasPrefix(gate, "L1-"):
		gs, ds, lo, sr = runLayer1WithReports(ctx, sliceDir, m, onlyGate(gate))
	case gate == "L2-dos":
		lane = invokeLayer2(ctx, alone, nil)
	case gate == kernelGate:
		lane = invokeLayer3Kernel(ctx, alone, nil)
	case gate == sparc64UserGate:
		lane = invokeLayer3SPARC64(ctx, alone, nil)
	case gate == sparc32Gate(m):
		lane = invokeLayer3(ctx, alone, nil)
	case strings.HasPrefix(gate, "L4-"):
		lane = layer4Invocation(ctx, alone, nil, onlyGate(gate))
	case strings.HasPrefix(gate, "L5-"):
		gs, ds = RunLayer5(ctx, sliceDir, m)
	}
	return onlyReport(ctx, sliceDir, m, gate, append(gs, lane.Gates...), append(ds, lane.Diags...), lo, sr)
}

// onlyReport is the report of RunVerifyOnly: the named gate and its layer's
// setup gate, judged as the full verify judges them, tier matrix included.
func onlyReport(ctx context.Context, sliceDir string, m *contract.Manifest, gate string, gs []diag.GateResult, ds []diag.Diagnostic, lo *diag.LockOrderReport, sr *diag.StackReport) diag.Report {
	// Only L4 has a setup gate today; it explains a failed toolchain step.
	setup := map[string]string{"L4": "L4-setup"}[gate[:strings.Index(gate, "-")]]
	keep := func(name string) bool { return name == gate || (setup != "" && name == setup) }

	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		AssertSites: m.AssertSites,
		Gates:       make([]diag.GateResult, 0, 2),
		Diagnostics: make([]diag.Diagnostic, 0),
	}
	if keep("L1-tartarus-lint") {
		rep.LockOrder = lo
		rep.Stack = sr
	}
	for _, g := range gs {
		if keep(g.Name) {
			rep.Gates = append(rep.Gates, g)
		}
	}
	for _, d := range ds {
		if keep(d.Gate) {
			rep.Diagnostics = append(rep.Diagnostics, d)
		}
	}
	// A gate that does not apply to this slice (env, triage) is reported as
	// skipped, never as a silent pass.
	produced := false
	for _, g := range rep.Gates {
		if g.Name == gate {
			produced = true
		}
	}
	if !produced {
		rep.Gates = append(rep.Gates, diag.GateResult{
			Name: gate, Status: diag.StatusSkipped,
			Summary: gateNotForSliceReason,
		})
	}

	if gate == gnuInventoryGate && isGNUTier(m.EffectiveCompliance()) {
		rep.Gates = nil
		addGNUInventory(&rep, sliceDir, m)
	}
	var plans map[string]gatePlan
	if plan, ok := PlansFor(sliceDir, m, sdkPresent())[gate]; ok && rep.Gates[0].Status != "" { // "": the tier matrix skips it
		plans = map[string]gatePlan{gate: plan}
	}
	judge(&rep, m.EffectiveCompliance(), plans)
	applyFloorAndClaim(&rep, m)
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(ctx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))
	diag.SortAndDedupe(&rep)
	return rep
}

func applyFloorAndClaim(rep *diag.Report, m *contract.Manifest) {
	if m.Triage == "foreign_quarantine" {
		rep.Coverage = &diag.FloorCoverage{Claim: "none", FloorSize: 0}
		rep.Claim = "none"
		rep.ClaimReason = "foreign_quarantine slices lose their compliance tier and make no MISRA C:2025 claim"
		return
	}
	rep.Coverage = diag.BuildFloorCoverage(m.EffectiveCompliance(), rep.Diagnostics)
	if rep.Coverage != nil && rep.Coverage.Claim == "none" {
		rep.Claim = "none"
		rep.ClaimReason = claimReason(m.EffectiveCompliance())
	}
}

// sanitizeDiagField strips control characters (including ANSI ESC/newlines)
// and caps length before interpolating manifest strings into diagnostic text.
func sanitizeDiagField(s string, maxLen int) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// annotateGeneratedDiagnostics notes the generator tool, version, and input
// files on any diagnostic pointing at a manifest generated[] output (CP 4.7, Q7).
func annotateGeneratedDiagnostics(sliceDir string, m *contract.Manifest, diags []diag.Diagnostic) {
	if m == nil || len(m.Generated) == 0 {
		return
	}
	for i := range diags {
		g, ok := m.GeneratedForFile(sliceDir, diags[i].File)
		if !ok {
			continue
		}
		tool := sanitizeDiagField(g.Tool, 64)
		ver := sanitizeDiagField(g.Version, 64)
		const maxAnnotatedInputs = 8
		cleanInputs := make([]string, 0, len(g.Inputs))
		for _, in := range g.Inputs {
			if len(cleanInputs) >= maxAnnotatedInputs {
				cleanInputs = append(cleanInputs, "...")
				break
			}
			cleanInputs = append(cleanInputs, sanitizeDiagField(in, 120))
		}
		inputs := strings.Join(cleanInputs, ", ")
		sourceRef := inputs
		if sourceRef == "" {
			rawCmd := strings.TrimSpace(g.Command)
			sourceRef = sanitizeDiagField(rawCmd, 120)
			if len(rawCmd) > 120 && len(sourceRef) >= 3 {
				sourceRef = sourceRef[:len(sourceRef)-3] + "..."
			}
		}
		var tag string
		if sourceRef != "" {
			tag = fmt.Sprintf("[generated by %s %s from %s]", tool, ver, sourceRef)
		} else {
			tag = fmt.Sprintf("[generated by %s %s]", tool, ver)
		}
		if !strings.Contains(diags[i].Message, tag) {
			if strings.TrimSpace(diags[i].Message) == "" {
				diags[i].Message = tag
			} else {
				diags[i].Message = diags[i].Message + " " + tag
			}
		}
		fileRef := sanitizeDiagField(diags[i].File, 120)
		fromClause := ""
		if sourceRef != "" {
			fromClause = " from " + sourceRef
		}
		var note string
		if contract.IsTartarusOwnedGenerator(g.Tool) || contract.IsTartarusOwnedGenerator(g.Command) {
			note = fmt.Sprintf("Generated by %s %s%s. Fix the generator input/template so %s passes the slice's declared tier (Q7: Tartarus-owned generated code may never be quarantined).",
				tool, ver, fromClause, fileRef)
		} else {
			note = fmt.Sprintf("Generated by %s %s%s. Fix the generator input/template so %s passes the slice's declared tier, or quarantine the whole slice (triage='foreign_quarantine'; the slice loses its compliance tier and tier contagion applies; no per-file exemption).",
				tool, ver, fromClause, fileRef)
		}
		if !strings.Contains(diags[i].Hint, note) {
			if strings.TrimSpace(diags[i].Hint) == "" {
				diags[i].Hint = note
			} else {
				diags[i].Hint = diags[i].Hint + " " + note
			}
		}
	}
}

func claimReason(tier string) string {
	switch {
	case contract.IsCxxTier(tier):
		return "MISRA C:2025 does not cover C++"
	case tier == contract.ComplianceC23Strict:
		return "C23 is outside MISRA C:2025 scope"
	default:
		return ""
	}
}

// A degraded probe must remain visible even when another test succeeds.
func pagingState(traces []TraceResult) string {
	state := ""
	for _, t := range traces {
		switch t.PagingState {
		case "DEGRADED_RESIDENT_ONLY":
			return t.PagingState
		case "SPILL_ALLOWED":
			state = t.PagingState
		case "RESIDENT_ONLY":
			if state == "" {
				state = t.PagingState
			}
		}
	}
	return state
}

func parsePagingState(stdout string) string {
	var states []TraceResult
	for line := range strings.Lines(stdout) {
		if s, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "T_PAGING:state="); ok {
			states = append(states, TraceResult{PagingState: s})
		}
	}
	return pagingState(states)
}
