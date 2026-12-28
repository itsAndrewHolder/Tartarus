package gates

import (
	"context"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// FormalVerifier defines a pluggable Layer 5 formal verification engine
// (CBMC in v1; Horkos, Tartarus's own Tier 0 C89 verifier for memory and lifetime
// proofs behind a Tartarus-owned front end, in v0.5.0; no weak-memory model checker, per Q26.)
type FormalVerifier interface {
	Name() string
	Verify(ctx context.Context, sliceDir string, m *contract.Manifest) gateOutput
}

// CBMCVerifier implements FormalVerifier using CBMC bounded model checking.
type CBMCVerifier struct{}

func (v *CBMCVerifier) Name() string { return "L5-cbmc" }

var (
	cbmcSitePropRe = regexp.MustCompile(`^\s*\[[^\]]+\].*tartarus-site-([0-9a-f]{8}):\s*([A-Z_]+)\s*$`)
	// cbmcPropFailRe is a property that fails; the file stands in the line only
	// when it is not the one of the header above it (two functions of one name).
	cbmcPropFailRe   = regexp.MustCompile(`^\s*\[([^\]]+)\]\s+(?:file\s+(\S+)\s+)?line\s+(\d+)\s+(.+):\s+FAILURE\s*$`)
	cbmcHoldsRe      = regexp.MustCompile(`^\s*\[[^\]]+\] .*: SUCCESS\s*$`)
	cbmcFuncHeaderRe = regexp.MustCompile(`^(\S+)\s+function\s+\S+`)
	cbmcFileLineRe   = regexp.MustCompile(`file\s+(\S+)\s+line\s+(\d+)(?:\s+function\s+\S+)?:\s*(.+)$`)
	cbmcColonLocRe   = regexp.MustCompile(`^([^:\s]+):(\d+)(?::\d+)?:\s*(.+)$`)
	cbmcInvFileRe    = regexp.MustCompile(`^\s*File:\s*(\S+:\d+)`)
	// cbmcCheckedRe is how CBMC counts the properties that it proved.
	cbmcCheckedRe   = regexp.MustCompile(`(?m)^\*\* 0 of (\d+) failed`)
	cbmcFailedRe    = regexp.MustCompile(`(?m)^\*\* (\d+) of \d+ failed`)
	cbmcInvReasonRe = regexp.MustCompile(`^\s*Reason:\s*(.+)$`)
)

// Verify runs CBMC over slice sources and either formal_harnesses or non-concurrent test harnesses.
func (v *CBMCVerifier) Verify(ctx context.Context, sliceDir string, m *contract.Manifest) gateOutput {
	stages := newL5StageCache(sliceDir, m)
	defer stages.cleanup()
	if facts, err := askExports(ctx, sliceDir, m); err == nil { // else functionProofs says why
		stages.exports = &facts
		ctx = withExportedNames(ctx, facts)
	}
	written := v.verifyWritten(ctx, sliceDir, m, stages)
	if envcfg.L5OnlyProgram() != "" { // CP 9.19: one program, and no question about the functions
		if written.Gate.Status == statusRan {
			written.Gate.Status, written.Gate.Summary = diag.StatusSkipped, measurement+written.Gate.Summary
		}
		return written
	}
	return functionProofs(ctx, sliceDir, m, stages, written)
}

// verifyWritten proves the programs that the slice's author wrote: its formal
// harnesses, or its tests used as harnesses.
func (v *CBMCVerifier) verifyWritten(ctx context.Context, origDir string, origM *contract.Manifest, stages *l5StageCache) gateOutput {
	if noProofHarness(origM) {
		return gateOutput{Gate: diag.GateResult{Name: v.Name(), Status: statusRan, Summary: noHarnessSkip}, asked: true}
	}
	firstForm := initialL5Form(origM)
	first, err := stages.get(ctx, firstForm)
	if err != nil {
		return cbmcSetupFailure(v.Name(), err)
	}
	programs := make([]l5Program, len(first.programs))
	for i, p := range first.programs {
		p.form = string(assertFormForProgram(origM.Name, p.harness, p.backend))
		programs[i] = p
	}

	if only := envcfg.L5OnlyProgram(); only != "" {
		if only == "list" {
			path := l5timing.Path()
			for _, p := range programs {
				_ = l5timing.Append(path, l5timing.Record{
					ID: l5timing.NewID(), Event: l5timing.EventEnd,
					Slice: origM.Name, Harness: p.harness, Backend: p.backend, Form: p.form,
					Status: "listed",
				})
			}
			return gateOutput{
				Gate: diag.GateResult{
					Name:    v.Name(),
					Status:  diag.StatusSkipped,
					Summary: fmt.Sprintf(measurement+"listed %d L5 programs", len(programs)),
				},
			}
		}
		var matchIdx int = -1
		var available []string
		for i, p := range programs {
			key := p.harness + "@" + p.backend
			available = append(available, key)
			if key == only {
				matchIdx = i
				break
			}
		}
		if matchIdx < 0 {
			return cbmcSetupFailure(v.Name(), fmt.Errorf("no L5 program matches %q (available: %s)", only, strings.Join(available, ", ")))
		}
		p := programs[matchIdx]
		out, elapsed := timeL5Program(origM.Name, p, func() (gateOutput, string) {
			return v.runProgramAt(ctx, stages, matchIdx, p, false)
		})
		out.Gate.Notes = append(out.Gate.Notes, l5BudgetNotes([]l5Program{p}, []time.Duration{elapsed}, FormalTimeout, envcfg.L5BudgetShare())...)
		out.reachedOn = reachedOnEach([]l5Program{p}, []gateOutput{out})
		return out
	}

	if first.total == 1 {
		out, elapsed := timeL5Program(origM.Name, programs[0], func() (gateOutput, string) {
			return v.runProgramAt(ctx, stages, 0, programs[0], true)
		})
		out.Gate.Notes = append(out.Gate.Notes, l5BudgetNotes(programs, []time.Duration{elapsed}, FormalTimeout, envcfg.L5BudgetShare())...)
		out.reachedOn = reachedOnEach(programs, []gateOutput{out})
		out.Gate.ProvenAsserts = hotAssertRecordsForStages(ctx, origDir, origM, stages, first, out.Gate)
		return out
	}

	// Pre-stage every form actually requested by programs before launching
	// workers so parallel L5 jobs never serialize on staging or charge staging
	// time to the first program of the second form.
	for _, p := range programs {
		if _, err := stages.get(ctx, opencode.FormalAssertForm(p.form)); err != nil {
			return cbmcSetupFailure(v.Name(), err)
		}
	}

	// Run the programs (at most L5Jobs at once, each in its own work
	// directory) and merge them in program order without collapsing a
	// failure; the merge is the serial one whatever the completion order.
	start := time.Now()
	jobs := envcfg.L5Jobs(len(programs), envcfg.SandboxResources())
	from := v.sharedProofs(ctx, stages, programs, jobs)
	result := v.runShared(origM.Name, programs, from, jobs, func(i int) (gateOutput, string) {
		return v.runProgramAt(ctx, stages, i, programs[i], false)
	})
	result.Gate.DurationMs = time.Since(start).Milliseconds()
	result.seen = append(result.seen, first.unreached...)
	if result.Gate.Status == diag.StatusSkipped {
		return result // with the front end's reason (CP 4.6c)
	}
	result.Gate.ProvenAsserts = hotAssertRecordsForStages(ctx, origDir, origM, stages, first, result.Gate)
	harnessCount := len(first.harnesses)
	if len(origM.FormalHarnesses) <= 1 {
		harnessCount = 1
	}
	if len(first.variants) > 1 {
		labels := make([]string, 0, len(first.variants))
		for _, variant := range first.variants {
			labels = append(labels, variant.label)
		}
		result.Gate.Summary = fmt.Sprintf("%s across %d formal harnesses x %d backends [%s] (%s, unwind=%s)",
			l5Word(result), harnessCount, len(first.variants), strings.Join(labels, ", "), first.stdLabel, l5Unwind(origM, result, len(programs)))
		if len(first.skipped) > 0 {
			result.Gate.Summary += fmt.Sprintf("; %d programs, %d skipped as unreachable [%s]",
				first.total, len(first.skipped), strings.Join(first.skipped, ", "))
		}
		return result
	}
	result.Gate.Summary = fmt.Sprintf("%s across %d formal harnesses (%s, unwind=%s)",
		l5Word(result), harnessCount, first.stdLabel, l5Unwind(origM, result, len(programs)))
	return result
}

type l5Stage struct {
	form          opencode.FormalAssertForm
	sliceDir      string
	m             *contract.Manifest
	tmpDir        string
	stageCleanup  func()
	stdLabel      string
	harnesses     []string
	variants      []backendVariant
	variantArgs   [][]string
	variantInputs [][]string
	programs      []l5Program
	total         int
	skipped       []string
	unreached     []string
	scope         *proofScope
}

type l5StageCache struct {
	origDir  string
	origM    *contract.Manifest
	mu       sync.Mutex
	byForm   map[opencode.FormalAssertForm]*l5Stage
	hasMask  bool
	keptMask []bool
	skipped  []string
	// unreached are the skipped programs as the gate's plan names them: the
	// sources show that the first backend's proof is theirs too.
	unreached []string
	total     int
	// exports are the slice's functions, asked for once (CP 9.13m).
	exports *exportFacts
}

func newL5StageCache(origDir string, origM *contract.Manifest) *l5StageCache {
	return &l5StageCache{
		origDir: origDir,
		origM:   origM,
		byForm:  make(map[opencode.FormalAssertForm]*l5Stage, 2),
	}
}

func (c *l5StageCache) cleanup() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, st := range c.byForm {
		if st.tmpDir != "" {
			_ = os.RemoveAll(st.tmpDir)
		}
		if st.stageCleanup != nil {
			st.stageCleanup()
		}
	}
}

func (c *l5StageCache) get(ctx context.Context, form opencode.FormalAssertForm) (*l5Stage, error) {
	form = opencode.NormalizeFormalAssertForm(form)
	c.mu.Lock()
	defer c.mu.Unlock()
	if st, ok := c.byForm[form]; ok {
		return st, nil
	}
	st, err := c.buildLocked(ctx, form)
	if err != nil {
		return nil, err
	}
	c.byForm[form] = st
	return st, nil
}

func (c *l5StageCache) buildLocked(ctx context.Context, form opencode.FormalAssertForm) (*l5Stage, error) {
	ctx = linttool.Topic(ctx, formalTopic(form))
	sliceDir, m, stageCleanup, err := stageAssertionForm(ctx, c.origDir, c.origM, form)
	if err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp("", "tartarus-l5-*")
	if err != nil {
		stageCleanup()
		return nil, err
	}
	fail := func(err error) (*l5Stage, error) {
		_ = os.RemoveAll(tmpDir)
		stageCleanup()
		return nil, err
	}

	harnesses := sliceTestPaths(sliceDir, m)
	if len(m.FormalHarnesses) > 0 {
		harnesses = make([]string, 0, len(m.FormalHarnesses))
		for _, fh := range m.FormalHarnesses {
			harnesses = append(harnesses, sliceDir+"/"+fh)
		}
	}

	stdArgs := cbmcStdArgs(m)
	stdLabel := cbmcStdLabel(stdArgs)
	args := append(append([]string{}, stdArgs...),
		"-D__CPROVER__",
		"-I"+laneIncludeDir(lanes.LaneAnalysis),
		"-I"+includeDir(),
		"-I"+sliceDir,
	)
	args = append(args, depIncludeArgs(m)...)
	args = append(args, u64OptIncludeArgs("analysis", m.EffectiveCompliance())...)
	args = append(args, hotproof.PropertyFlags...)
	args = append(args,
		"--unwind", fmt.Sprintf("%d", m.EffectiveCBMCUnwind()),
		"--unwinding-assertions",
		l5CellsOption, l5Cells,
	)
	verifyInputs, err := cbmcRuntimeInputs(tmpDir)
	if err != nil {
		return fail(err)
	}
	runtimeInputs := append(rtMathSourcePath(m), verifyInputs...)
	// CP 5.12: a concurrent slice links the analysis lane's sync backend.
	runtimeInputs = append(runtimeInputs, syncBackendInputs(m, lanes.LaneAnalysis)...)
	var runtimeArgs []string
	for _, input := range runtimeInputs {
		if m.EffectiveCompliance() == contract.CompliancePortable {
			input, err = rewriteCBMCRuntimeWithForm(ctx, tmpDir, input, m, form)
			if err != nil {
				return fail(err)
			}
		}
		runtimeArgs = append(runtimeArgs, input)
	}

	// Each declared formal harness, or (CP 7.13b) each test program used as
	// a harness, supplies its own entry point and so is its own program.
	perHarness := len(m.FormalHarnesses) > 1 ||
		(len(m.FormalHarnesses) == 0 && m.PerProgramTests() && len(harnesses) > 1)
	stagedHarnesses, harnessIncludes, err := cbmcHarnessInputs(tmpDir, harnesses)
	if err != nil {
		return fail(err)
	}

	// CP 6.5: a slice whose sources carry source_when predicates is proved
	// once per backend variant (each distinct per-lane source selection), so
	// every backend meets the same harness properties.
	variants := backendVariants(m)
	var programs []l5Program
	var variantArgs, variantInputs [][]string
	for vi, variant := range variants {
		vargs := slices.Clone(args)
		inputs := append(sliceSourcePaths(sliceDir, m, variant.lane), depSourcePaths(m, variant.lane)...)
		inputs = append(inputs, formalModelPaths(sliceDir, m, variant.lane)...)
		inputs = append(inputs, runtimeArgs...)
		// CP 7.12: a variant that links core/t_os's posix backend proves
		// against the nondeterministic OS.
		osModel, err := osModelInputs(tmpDir, variant.lane, inputs)
		if err != nil {
			return fail(err)
		}
		inputs = append(inputs, osModel...)
		variantInputs = append(variantInputs, slices.Clone(inputs))
		vargs = append(vargs, inputs...)
		variantArgs = append(variantArgs, slices.Clone(vargs))
		vargs = append(vargs, harnessIncludes...)
		if len(osModel) > 0 {
			// CP 8.21a: the model OS checks resource balance when the
			// program ends (tartarus_l5_entry, include/tartarus_cbmc_os.c).
			vargs = append(vargs, l5BalanceArgs...)
		}
		backend := l5Backend(variant)
		if !perHarness {
			names := make([]string, len(harnesses))
			for i, h := range harnesses {
				names[i] = filepath.Base(h)
			}
			programs = append(programs, l5Program{label: variant.label, args: append(vargs, stagedHarnesses...), variant: vi,
				harness: strings.Join(names, "+"), backend: backend})
			continue
		}
		// Each declared formal harness supplies its own entry point.
		for i, harness := range harnesses {
			label := filepath.Base(harness)
			if variant.label != "" {
				label = variant.label + " " + label
			}
			programs = append(programs, l5Program{label: label, args: append(slices.Clone(vargs), stagedHarnesses[i]), variant: vi, group: i,
				harness: filepath.Base(harness), backend: backend})
		}
	}
	if !c.hasMask {
		c.total = len(programs)
		c.hasMask = true
		if len(variants) > 1 && envcfg.L5SkipUnreached() {
			// CP 7.12a: a harness whose program reaches no variant-dependent
			// function runs once, on the first variant.
			groups := [][]string{harnesses}
			if perHarness {
				groups = make([][]string, len(harnesses))
				for i, h := range harnesses {
					groups[i] = []string{h}
				}
			}
			var includeDirs []string
			for _, a := range append(slices.Clone(args), harnessIncludes...) {
				if strings.HasPrefix(a, "-I") {
					includeDirs = append(includeDirs, strings.TrimPrefix(a, "-I"))
				}
			}
			reaches, doubt := l5Reaching(groups, variantInputs, includeDirs)
			if doubt == "" {
				mask, kept, skipped := skipUnreachedMask(programs, reaches)
				c.keptMask, c.skipped = mask, skipped
				for i, p := range programs {
					if !mask[i] {
						c.unreached = append(c.unreached, proofItem(p.harness, p.backend))
					}
				}
				programs = kept
			}
		}
	} else if c.keptMask != nil {
		var kept []l5Program
		for i, p := range programs {
			if i < len(c.keptMask) && c.keptMask[i] {
				kept = append(kept, p)
			}
		}
		programs = kept
	}

	// CP 7.17a / 7.19g: the proof cache sees the inputs as staged for this
	// form, before any program runs, and keys explicitly on the form.
	scope := newProofScope(ctx, c.origM.Name, l5ProofRoots(tmpDir, sliceDir, c.origDir, m, c.origM), m.AssertSites).withAssertForm(form)
	return &l5Stage{
		form: form, sliceDir: sliceDir, m: m, tmpDir: tmpDir, stageCleanup: stageCleanup,
		stdLabel: stdLabel, harnesses: harnesses, variants: variants,
		variantArgs: variantArgs, variantInputs: variantInputs,
		programs: programs, total: c.total, skipped: c.skipped, unreached: c.unreached, scope: scope,
	}, nil
}

// initialL5Form picks which assert form to stage first so slices whose
// programs all select bare avoid building an unused halting stage.
func initialL5Form(m *contract.Manifest) opencode.FormalAssertForm {
	if env := envcfg.L5AssertForm(); env != "" {
		if form, ok := opencode.ParseFormalAssertForm(env); ok {
			return form
		}
	}
	for _, p := range l5Names(m) {
		if assertFormForProgram(m.Name, p.harness, p.backend) == opencode.FormalAssertBare {
			return opencode.FormalAssertBare
		}
	}
	return opencode.FormalAssertHalting
}

// l5Names names every CBMC program of the slice from its manifest: each
// declared formal harness, or (CP 7.13b) each test program used as a harness,
// with each backend of the sources. buildLocked builds them.
func l5Names(m *contract.Manifest) []l5Program {
	harnesses := m.Tests
	if len(m.FormalHarnesses) > 0 {
		harnesses = m.FormalHarnesses
	}
	names := make([]string, len(harnesses))
	for i, h := range harnesses {
		names[i] = filepath.Base(h)
	}
	if len(names) > 1 && len(m.FormalHarnesses) == 0 && !m.PerProgramTests() {
		names = []string{strings.Join(names, "+")}
	}
	var out []l5Program
	for _, variant := range backendVariants(m) {
		for _, name := range names {
			out = append(out, l5Program{harness: name, backend: l5Backend(variant)})
		}
	}
	return out
}

// programArgs finds the program matching (idx, p.harness, p.backend) in st.
func (st *l5Stage) programArgs(idx int, p l5Program) ([]string, error) {
	if idx >= 0 && idx < len(st.programs) && st.programs[idx].harness == p.harness && st.programs[idx].backend == p.backend {
		return st.programs[idx].args, nil
	}
	for _, cand := range st.programs {
		if cand.harness == p.harness && cand.backend == p.backend {
			return cand.args, nil
		}
	}
	return nil, fmt.Errorf("L5 %s stage missing program %s (%s)", st.form, p.harness, p.backend)
}

// runProgramAt proves program idx under its configured assert form; if bare
// fails (and single-program measurement no-fallback is not set), it re-runs
// that program under halting so reported sites name the true first failing
// site (CP 7.19g). Returns the output and the effective form label for timing.
func (v *CBMCVerifier) runProgramAt(ctx context.Context, stages *l5StageCache, idx int, p l5Program, single bool) (gateOutput, string) {
	form := opencode.NormalizeFormalAssertForm(opencode.FormalAssertForm(p.form))
	st, err := stages.get(ctx, form)
	if err != nil {
		return cbmcSetupFailure(v.Name(), err), string(form)
	}
	pargs, err := st.programArgs(idx, p)
	if err != nil {
		return cbmcSetupFailure(v.Name(), err), string(form)
	}
	work := st.tmpDir
	if !single {
		work = filepath.Join(st.tmpDir, fmt.Sprintf("prog-%d", idx))
		if err := os.MkdirAll(work, 0o700); err != nil {
			return cbmcSetupFailure(v.Name(), err), string(form)
		}
	}
	out := v.verifyProgram(withProofScope(ctx, st.scope), st.sliceDir, work, st.stdLabel, pargs, st.m).ran(proofItem(p.harness, p.backend))
	dropGoto(work)
	noFallback := envcfg.L5OnlyProgram() != "" && envcfg.L5NoFallback()
	if form == opencode.FormalAssertBare && out.Gate.Status == diag.StatusFail && !noFallback {
		hst, herr := stages.get(ctx, opencode.FormalAssertHalting)
		if herr != nil {
			return cbmcSetupFailure(v.Name(), herr), "bare->halting"
		}
		hargs, herr := hst.programArgs(idx, p)
		if herr != nil {
			return cbmcSetupFailure(v.Name(), herr), "bare->halting"
		}
		rerunWork := filepath.Join(hst.tmpDir, fmt.Sprintf("prog-%d-halting", idx))
		if err := os.MkdirAll(rerunWork, 0o700); err != nil {
			return cbmcSetupFailure(v.Name(), err), "bare->halting"
		}
		out = v.verifyProgram(withProofScope(ctx, hst.scope), hst.sliceDir, rerunWork, hst.stdLabel, hargs, hst.m).ran(proofItem(p.harness, p.backend))
		dropGoto(rerunWork)
		return out, "bare->halting"
	}
	return out, string(form)
}

func hotAssertRecordsForStages(ctx context.Context, origDir string, origM *contract.Manifest, stages *l5StageCache, first *l5Stage, gate diag.GateResult) []diag.ProvenAssert {
	hasHot := false
	for _, site := range first.m.AssertSites.Sites {
		if site.Kind == "hot" && slices.Contains(origM.AllSources(), strings.TrimPrefix(site.File, origM.Name+"/")) {
			hasHot = true
			break
		}
	}
	if !hasHot {
		return nil
	}
	hotForm := opencode.FormalAssertHalting
	if envcfg.L5AssertForm() == string(opencode.FormalAssertBare) {
		hotForm = opencode.FormalAssertBare
	}
	st, err := stages.get(ctx, hotForm)
	if err != nil {
		st = first
	}
	return hotAssertRecords(withProofScope(ctx, st.scope), origDir, origM, st.sliceDir, st.m, st.tmpDir, st.variantArgs, gate)
}

// l5ProofRoots names the directories whose paths differ between runs: L5's
// temp dir, the staged and the mounted slice, and every dependency.
func l5ProofRoots(tmpDir, sliceDir, origDir string, m, origM *contract.Manifest) []proofRoot {
	roots := []proofRoot{{"l5tmp", tmpDir}, {"slice", sliceDir}, {"src", origDir}}
	for _, d := range m.ResolvedDeps {
		roots = append(roots, proofRoot{"dep:" + d.Name, d.Dir})
	}
	for _, d := range origM.ResolvedDeps {
		roots = append(roots, proofRoot{"srcdep:" + d.Name, d.Dir})
	}
	return roots
}

// skipUnreached drops the programs of later backend variants whose harness
// group reaches no variant-dependent function, but keeps the first program
// of every variant (Andrew, 2026-12-10): CBMC lists the assertions of a
// variant's own sources only in that variant's programs, so each variant
// keeps the property list the serial run had.
func skipUnreached(programs []l5Program, reaches []bool) ([]l5Program, []string) {
	_, kept, skipped := skipUnreachedMask(programs, reaches)
	return kept, skipped
}

func skipUnreachedMask(programs []l5Program, reaches []bool) ([]bool, []l5Program, []string) {
	keep := make([]bool, len(programs))
	hasKept := map[int]bool{}
	for i, p := range programs {
		keep[i] = p.variant == 0 || reaches[p.group]
		hasKept[p.variant] = hasKept[p.variant] || keep[i]
	}
	for i, p := range programs {
		if !hasKept[p.variant] {
			keep[i], hasKept[p.variant] = true, true
		}
	}
	var kept []l5Program
	var skipped []string
	for i, p := range programs {
		if keep[i] {
			kept = append(kept, p)
		} else {
			skipped = append(skipped, p.label)
		}
	}
	return keep, kept, skipped
}

// l5Program is one CBMC program of L5: a harness (or every harness, when
// the slice declares at most one) on one backend variant. harness and
// backend name it in the timing file and in budget notes (CP 7.19f).
type l5Program struct {
	label   string
	args    []string
	variant int
	group   int
	harness string
	backend string
	form    string
}

// l5Backend names a backend variant: its conditional sources, or "default"
// for a slice with a single source selection.
func l5Backend(v backendVariant) string {
	if v.label != "" {
		return v.label
	}
	return "default"
}

// l5Unwind is the number of loop steps that the proofs took: cbmc_unwind, and how
// many of all the programs were asked with more.
func l5Unwind(m *contract.Manifest, out gateOutput, programs int) string {
	steps := strconv.Itoa(m.EffectiveCBMCUnwind())
	if out.moreSteps > 0 {
		steps += fmt.Sprintf(", %d for %d of %d", everyInputUnwind, out.moreSteps, programs)
	}
	return steps
}

// l5Word is how a proof ended, for the summary and the timing file.
func l5Word(out gateOutput) string {
	if out.Gate.Status == statusRan {
		return "pass"
	}
	return out.Gate.Status
}

// timeL5Program runs one program and records its start and end in the
// run's timing file (CP 7.19f; l5timing: written per program, never parsed
// from stdout). It returns the program's output and the wall time this run
// spent on it (a proof-cache hit is short). A failed write changes nothing.
func timeL5Program(slice string, p l5Program, run func() (gateOutput, string)) (gateOutput, time.Duration) {
	path := l5timing.Path()
	rec := l5timing.Record{ID: l5timing.NewID(), Event: l5timing.EventStart, Slice: slice, Harness: p.harness, Backend: p.backend, Form: p.form}
	start := time.Now()
	rec.StartMs = start.UnixMilli()
	_ = l5timing.Append(path, rec)
	out, finalForm := run()
	elapsed := time.Since(start)
	rec.Event = l5timing.EventEnd
	if finalForm != "" {
		rec.Form = finalForm
	}
	rec.EndMs = rec.StartMs + elapsed.Milliseconds()
	rec.ElapsedMs = elapsed.Milliseconds()
	rec.Status = l5Word(out)
	_ = l5timing.Append(path, rec)
	return out, elapsed
}

// l5BudgetNotes names, in program order, every program whose wall time
// passed its budget: share percent of the formal timeout (CP 7.19f). The
// notes are report notes, never diagnostics, and change no deadline.
func l5BudgetNotes(programs []l5Program, elapsed []time.Duration, timeout time.Duration, share int) []string {
	budget := timeout * time.Duration(share) / 100
	var notes []string
	for i, p := range programs {
		if i >= len(elapsed) || elapsed[i] <= budget {
			continue
		}
		notes = append(notes, fmt.Sprintf("L5 harness %s (backend %s) took %s, past its budget of %s (%d%% of the %s formal timeout)",
			p.harness, p.backend, elapsed[i].Round(100*time.Millisecond), budget, share, timeout))
	}
	return notes
}

// runPrograms proves programs, at most jobs at once, each in its own work
// directory under tmpDir (goto binaries have fixed names), and merges them
// in program order.
func (v *CBMCVerifier) runPrograms(ctx context.Context, sliceDir, tmpDir, stdLabel string, programs []l5Program, m *contract.Manifest, jobs int) gateOutput {
	return v.runProgramsWith(m.Name, programs, jobs, func(i int) (gateOutput, string) {
		work := filepath.Join(tmpDir, fmt.Sprintf("prog-%d", i))
		if err := os.MkdirAll(work, 0o700); err != nil {
			return cbmcSetupFailure(v.Name(), err), programs[i].form
		}
		return v.verifyProgram(ctx, sliceDir, work, stdLabel, programs[i].args, m), programs[i].form
	})
}

func (v *CBMCVerifier) runProgramsWith(slice string, programs []l5Program, jobs int, run func(i int) (gateOutput, string)) gateOutput {
	from := make([]int, len(programs))
	for i := range from {
		from[i] = i
	}
	return v.runShared(slice, programs, from, jobs, run)
}

// runShared is runProgramsWith where program i takes the answer of program from[i]
// (sharedProofs). Only a proof that passed is taken; after any other end the program
// is proved itself.
func (v *CBMCVerifier) runShared(slice string, programs []l5Program, from []int, jobs int, run func(i int) (gateOutput, string)) gateOutput {
	elapsed := make([]time.Duration, len(programs))
	outs := make([]gateOutput, len(programs))
	prove := func(i int) {
		outs[i], elapsed[i] = timeL5Program(slice, programs[i], func() (gateOutput, string) {
			return run(i)
		})
	}
	var own, rest []int
	for i, at := range from {
		if at == i {
			own = append(own, i)
		}
	}
	each(own, jobs, prove)
	for i, at := range from {
		switch {
		case at == i:
		case outs[at].Gate.Status == statusRan && len(outs[at].Diags) == 0:
			outs[i] = outs[at].standsFor(programs[at], programs[i])
		default:
			rest = append(rest, i)
		}
	}
	each(rest, jobs, prove)
	labels := make([]string, len(programs))
	for i, p := range programs {
		labels[i] = p.label
	}
	result := mergeL5Programs(v.Name(), labels, outs)
	result.reachedOn = reachedOnEach(programs, outs)
	result.Gate.Notes = append(result.Gate.Notes, l5BudgetNotes(programs, elapsed, FormalTimeout, envcfg.L5BudgetShare())...)
	return result
}

// reachedOnEach are the functions that the proofs reach, by backend variant (CP
// 9.13m): a body that only one variant has is proved there or nowhere. Where a
// harness was not run on a variant, because its sources show that the first variant's
// program is the same (skipUnreached), that one stands for it. A program that took the
// answer of an equal one (runShared) has the functions of that one.
func reachedOnEach(programs []l5Program, outs []gateOutput) []map[string]bool {
	var on []map[string]bool
	ran := map[[2]int]bool{}
	for _, p := range programs {
		for len(on) <= p.variant {
			on = append(on, map[string]bool{})
		}
		ran[[2]int{p.group, p.variant}] = true
	}
	for v := range on {
		for i, p := range programs {
			if p.variant == v || p.variant == 0 && !ran[[2]int{p.group, v}] {
				for _, name := range outs[i].reached {
					on[v][name] = true
				}
			}
		}
	}
	return on
}

// runL5Programs runs programs 0..n-1 with at most jobs at once and returns
// their outputs by program index (CP 7.12a). jobs 1 is the serial path.
func runL5Programs(n, jobs int, run func(i int) gateOutput) []gateOutput {
	outs := make([]gateOutput, n)
	jobs = max(1, min(jobs, n))
	if jobs == 1 {
		for i := range n {
			outs[i] = run(i)
		}
		return outs
	}
	sem := make(chan struct{}, jobs)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			outs[i] = run(i)
		}()
	}
	wg.Wait()
	return outs
}

// mergeL5Programs folds program outputs in index order: the status, every
// site's instances, and the diagnostics prefixed by the program's label. A
// site is pass only when every program that instantiated it passed it and
// the gate passed.
func mergeL5Programs(name string, labels []string, outs []gateOutput) gateOutput {
	result := gateOutput{Gate: diag.GateResult{Name: name, Status: statusRan}, asked: true}
	result.Gate.AssertProperties = make(map[string]diag.AssertProperty)
	for i, out := range outs {
		if out.Gate.Status == diag.StatusFail || result.Gate.Status == statusRan {
			result.Gate.Status, result.Gate.Summary = out.Gate.Status, out.Gate.Summary
		}
		result.seen = append(result.seen, out.seen...)
		result.asked = result.asked && out.asked
		result.moreSteps += out.moreSteps
		for _, note := range out.Gate.Notes { // one harness on several backends says it once
			if !slices.Contains(result.Gate.Notes, note) {
				result.Gate.Notes = append(result.Gate.Notes, note)
			}
		}
		for id, row := range out.Gate.AssertProperties {
			current := result.Gate.AssertProperties[id]
			switch {
			case current.Status == diag.StatusFail || row.Status == diag.StatusFail:
				row.Status = diag.StatusFail
			case (current.Instances > 0 && current.Status != diag.StatusPass) ||
				(row.Instances > 0 && row.Status != diag.StatusPass):
				row.Status = diag.StatusSkipped
			case current.Instances > 0 || row.Instances > 0:
				row.Status = diag.StatusPass
			}
			row.Instances += current.Instances
			result.Gate.AssertProperties[id] = row
		}
		for _, diagnostic := range out.Diags {
			diagnostic.Message = labels[i] + ": " + diagnostic.Message
			result.Diags = append(result.Diags, diagnostic)
		}
	}
	for id, row := range result.Gate.AssertProperties {
		if result.Gate.Status != statusRan && row.Status == diag.StatusPass {
			row.Status = diag.StatusSkipped
			result.Gate.AssertProperties[id] = row
		}
	}
	return result
}

// formalModelPaths returns C reference models (manifest formal_models, CP 9.5)
// for the slice and its resolved dependencies when that slice/dep selects at
// least one isolated assembly source on lane (or on the analysis lane, which
// selects no assembly and no asm_arch C backend). This lets CBMC verify both
// the sequential C model of assembly-backed slices and any C lane backend
// (such as DOS) without duplicate symbol definitions.
func formalModelPaths(sliceDir string, m *contract.Manifest, lane string) []string {
	l := selectionLane(lane)
	needsModel := func(mf *contract.Manifest) bool {
		if len(mf.FormalModels) == 0 || !mf.HasAsmSources() {
			return false
		}
		if lane == "" || lane == lanes.LaneAnalysis {
			return true
		}
		// If this lane selects a lane-specific C backend (e.g. t_atomic_dos.c
		// on the DOS lanes), CBMC proves that C backend directly instead of the
		// assembly formal model. Otherwise (any assembly lane, even if this
		// representative lane lacks an asm body of its own) include the model.
		return !slices.ContainsFunc(mf.AllSources(), func(s string) bool { return mf.LaneCBackend(s, l) })
	}
	var out []string
	if needsModel(m) {
		for _, fm := range m.FormalModels {
			out = append(out, filepath.Join(sliceDir, filepath.Clean(fm)))
		}
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && needsModel(d.Manifest) {
			for _, fm := range d.Manifest.FormalModels {
				out = append(out, filepath.Join(d.Dir, filepath.Clean(fm)))
			}
		}
	}
	return out
}

// backendVariant is one backend selection that L5-cbmc proves and
// L1-cppcheck-misra checks as a whole program: the sources lane compiles,
// labelled by its conditional sources ("" when there are none).
type backendVariant struct {
	lane  string
	label string
}

// backendVariants returns one variant per distinct source selection over
// the executing lanes (CP 6.5 source_when, slice and dependencies), in
// registry order. A slice without source_when has the single analysis
// variant, exactly the pre-6.5 run.
func backendVariants(m *contract.Manifest) []backendVariant {
	// The label lists the conditional files the lane builds (CP 7.13a:
	// SourceOnLaneFacts, so another arch's assembly never counts), not the
	// lane's export file set.
	conditional := func(mf *contract.Manifest, lane string) []string {
		l := selectionLane(lane)
		var out []string
		for _, s := range mf.AllSources() {
			if _, ok := mf.SourceCondition(s); ok && mf.SourceOnLaneFacts(s, l) {
				out = append(out, filepath.Base(s))
			}
		}
		return out
	}
	// CP 7.13b: a test's predicate selects a test program, not a source.
	has := m.HasSourceConditions()
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && d.Manifest.HasSourceConditions() {
			has = true
		}
	}
	if !has {
		return []backendVariant{{lane: lanes.LaneAnalysis}}
	}
	seen := map[string]bool{}
	var out []backendVariant
	for _, l := range lanes.All() {
		if l.Name == lanes.LaneAnalysis {
			continue
		}
		sel := conditional(m, l.Name)
		for _, d := range m.ResolvedDeps {
			if d.Manifest != nil {
				sel = append(sel, conditional(d.Manifest, l.Name)...)
			}
		}
		label := strings.Join(sel, "+")
		if seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, backendVariant{lane: l.Name, label: label})
	}
	return out
}

func (v *CBMCVerifier) verifyProgram(ctx context.Context, sliceDir, tmpDir, stdLabel string, args []string, m *contract.Manifest) gateOutput {
	res, pending, fail := v.prove(ctx, sliceDir, tmpDir, stdLabel, args, m)
	if fail != nil {
		return *fail
	}
	unwind := m.EffectiveCBMCUnwind()
	moreSteps := 0
	var notes []string
	// The loops of a dependency may need more steps than the author chose for the
	// slice (CP 9.13m). A proof that lacks nothing else is asked once more, as the
	// generated programs are; that loops end is still checked. Only an answer takes
	// the place of the first one. How long the first took decides nothing: a busy
	// computer would change the verdict.
	if at := slices.Index(args, "--unwind") + 1; at > 0 && unwind < everyInputUnwind && readAnswer(res).steps {
		more := slices.Clone(args)
		more[at] = strconv.Itoa(everyInputUnwind)
		again, run, _ := v.prove(ctx, sliceDir, tmpDir, stdLabel, more, m)
		note := fmt.Sprintf("%s: a loop needs more steps than cbmc_unwind %d, so this proof was asked with %d", harnessOf(args, sliceDir, m), unwind, everyInputUnwind)
		switch a := readAnswer(again); {
		case a.holds || len(a.failed) > 0:
			again.Duration += res.Duration
			res, pending, args = again, run, more
			unwind, moreSteps = everyInputUnwind, 1
		case a.steps:
			note += ", which is not enough either"
		default:
			note += ", without an answer: " + a.why
		}
		notes = append(notes, note)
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

	if res.Signaled && res.Signal == int(syscall.SIGKILL) {
		// CP 7.12a: only the kernel's OOM killer sends an untimed SIGKILL
		// here; a killed program proved nothing and found nothing.
		return gateOutput{
			Gate: diag.GateResult{Name: v.Name(), Status: diag.StatusFail, DurationMs: durMs, Summary: "killed (out of memory)"},
			Diags: []diag.Diagnostic{{
				Gate: v.Name(), Tool: "cbmc", RuleID: "T-L5-OOM", Severity: "error",
				Message: "CBMC was killed by SIGKILL without a timeout: the check container ran out of memory.",
			}},
		}
	}
	combined := res.Stdout + "\n" + res.Stderr
	status, summary, diags := classifyCBMCOutput(v.Name(), res.ExitCode, combined, sliceDir, stdLabel, unwind, isTier0Manifest(m))
	if status == statusRan && !cbmcProvedIn(combined, args) {
		status, summary = diag.StatusFail, "CBMC names no property of the program"
		diags = append(diags, diag.Diagnostic{
			Gate: v.Name(), Tool: "cbmc", RuleID: "T-L5-CBMC", Severity: "error",
			Message: "CBMC says VERIFICATION SUCCESSFUL, but lists no property of a file that it was given.",
		})
	}
	asm := assemblyOf(sliceDir, m)
	if len(asm.syms) > 0 {
		locateFrameFailures(ctx, sliceDir, tmpDir, args, diags)
	}
	if len(m.AssertSites.Sites) == 0 {
		locate := args
		if len(asm.syms) > 0 {
			// CP 9.13d: with assembly the check ran on the instrumented
			// goto program, not on the C files args names.
			locate = asmCheckArgs(tmpDir, args)
		}
		locateAssertFailures(ctx, sliceDir, tmpDir, locate, diags)
	}
	properties := cbmcSiteProperties(combined, m.AssertSites, status == statusRan)
	var failures []string
	for id, property := range properties {
		if property.Status == diag.StatusFail {
			failures = append(failures, id)
		}
	}
	sort.Strings(failures)
	if len(failures) != 0 {
		diags = slices.DeleteFunc(diags, func(d diag.Diagnostic) bool {
			for _, id := range failures {
				if strings.Contains(d.Message, "tartarus-site-"+id) {
					return true
				}
			}
			return false
		})
	}
	for _, id := range failures {
		site := m.AssertSites.Sites[id]
		diags = append(diags, diag.Diagnostic{
			Gate: v.Name(), Tool: "cbmc", RuleID: "T-L5-CBMC", Severity: "error",
			File: site.File, Line: site.Line, Column: site.Column,
			Message: fmt.Sprintf("Assertion site %s failed: %s", id, site.CondText),
		})
		status = diag.StatusFail
		summary = fmt.Sprintf("VERIFICATION FAILED (%s)", stdLabel)
	}
	// Only a program that passed is stored; failures always run again. What it
	// proves holds for the inputs that get somewhere (CP 9.13m).
	var reached []string
	asked := false
	if status == statusRan && len(diags) == 0 {
		if pending != nil {
			pending.commit(res)
		}
		names := exportedNames(ctx)
		harness := harnessOf(args, sliceDir, m)
		result, _ := m.TestExitOf(harness)
		reach := askReach(ctx, tmpDir, args, asm, names, result, false)
		reached, asked = reach.functions, reach.known
		if why := reach.nothing(names, result); why != "" {
			status, summary = diag.StatusFail, "a proof proves nothing"
			diags = append(diags, emptyProof(v.Name(), harness, reach.line, why))
		} else if len(m.FormalHarnesses) > 0 && !checksTheSlice(combined, args, sliceDir, m) {
			status, summary = diag.StatusFail, "a proof proves nothing"
			diags = append(diags, emptyProof(v.Name(), harness, reach.line, silentProof))
		}
	}
	return gateOutput{
		reached: reached, asked: asked, moreSteps: moreSteps,
		Gate: diag.GateResult{
			Name:             v.Name(),
			Status:           status,
			DurationMs:       durMs,
			Summary:          summary,
			AssertProperties: properties,
			Notes:            notes,
		},
		Diags: diags,
	}
}

// prove runs CBMC on one written program, or takes the stored run of it. The third
// result says what went wrong before CBMC started.
func (v *CBMCVerifier) prove(ctx context.Context, sliceDir, tmpDir, stdLabel string, args []string, m *contract.Manifest) (cmdResult, *proofRun, *gateOutput) {
	scope := proofScopeFrom(ctx).withWork(tmpDir)
	if asm := assemblyOf(sliceDir, m); len(asm.syms) > 0 {
		// CP 3.4: CBMC cannot read assembly. Compile the C with goto-cc, give
		// each assembly function that it calls a body made from its frame (CP
		// 9.14a), then check the C as usual.
		// CP 7.17a: the whole pipeline is one proof (its key is the goto-cc
		// input, the functions with their frames and all three tools' versions).
		cached, hit, run := scope.lookup(ctx, "asm-prove", "cbmc", []string{"goto-cc", "goto-instrument", "cbmc"}, tmpDir, args, asm.key())
		if hit {
			return cached, nil, nil
		}
		res, fail := runCBMCWithAsm(ctx, v.Name(), sliceDir, tmpDir, stdLabel, args, asm, isTier0Manifest(m))
		run.audit(res)
		return res, run, fail
	}
	cached, hit, run := scope.lookup(ctx, "prove", "cbmc", []string{"cbmc"}, tmpDir, args, nil)
	if hit {
		return cached, nil, nil
	}
	res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", args...)
	run.audit(res)
	return res, run, nil
}

// stored says whether prove would take its answer from the store.
func (v *CBMCVerifier) stored(ctx context.Context, sliceDir, tmpDir string, args []string, m *contract.Manifest) bool {
	scope := proofScopeFrom(ctx).withWork(tmpDir)
	if asm := assemblyOf(sliceDir, m); len(asm.syms) > 0 {
		return scope.holds(ctx, "asm-prove", "cbmc", []string{"goto-cc", "goto-instrument", "cbmc"}, tmpDir, args, asm.key())
	}
	return scope.holds(ctx, "prove", "cbmc", []string{"cbmc"}, tmpDir, args, nil)
}

// cbmcTraceStateRe is one step of a CBMC text trace.
var cbmcTraceStateRe = regexp.MustCompile(`^State \d+ file (.+?) function .+ line (\d+) thread (\d+)$`)

// cbmcRuntimeDir holds the runtime copy that the CBMC programs of one stage
// link.
func cbmcRuntimeDir(tmpDir string) string { return filepath.Join(tmpDir, "cbmc-runtime") }

// cbmcThreadRe reads the thread from the location under "Violated property:".
var cbmcThreadRe = regexp.MustCompile(`^\s*file .+ line \d+ thread (\d+)\s`)

// locateAssertFailures (CP 9.13c, for the promise of CP 4.6c) gives a failed
// t_assert its own file and line. Only Tier 0 slices carry site ids; in every
// other tier the failing property sits in the injected t_assert_fail, and the
// finding named a temporary copy of it. The counterexample of that property
// names the call: the last step of the failing thread outside the runtime is
// the t_assert. Without a complete counterexample the finding stays as it is.
func locateAssertFailures(ctx context.Context, sliceDir, tmpDir string, args []string, diags []diag.Diagnostic) {
	for i := range diags {
		prop, ok := strings.CutPrefix(diags[i].Message, "Property ")
		prop, _, _ = strings.Cut(prop, " ")
		if !ok || !strings.HasPrefix(prop, "t_assert_fail.assertion.") {
			continue
		}
		res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", append(slices.Clone(args), "--trace", "--property", prop)...)
		if res.TimedOut {
			continue
		}
		if file, line, ok := readTrace(res.Stdout, prop).caller(); ok {
			diags[i].File, diags[i].Line = cbmcRelFile(file, sliceDir), line
			diags[i].Message = "Assertion failed: a t_assert condition can be false here."
		}
	}
}

// cbmcTrace is a counterexample: its steps, and what CBMC says below them of
// the property that they violate. Both are empty without a complete one.
type cbmcTrace struct{ steps, violated string }

func readTrace(output, property string) cbmcTrace {
	_, steps, found := strings.Cut(output, "\nTrace for "+property+":")
	steps, violated, complete := strings.Cut(steps, "\nViolated property:")
	if !found || !complete {
		return cbmcTrace{}
	}
	return cbmcTrace{steps: steps, violated: violated}
}

// caller is the last place that the failing thread was at outside the runtime.
func (t cbmcTrace) caller() (file string, line int, ok bool) {
	return t.last(func(path string) bool {
		// Of several programs, each has a work directory of its own below
		// the stage that holds the runtime copy: compare the directory's name.
		return filepath.Base(filepath.Dir(path)) != filepath.Base(cbmcRuntimeDir("")) && !strings.HasPrefix(path, "<")
	})
}

// last is the last place that the failing thread was at in a file that counts.
func (t cbmcTrace) last(counts func(path string) bool) (file string, line int, ok bool) {
	thread := cbmcThreadRe.FindStringSubmatch(t.violated)
	if thread == nil {
		return "", 0, false
	}
	for _, step := range strings.Split(t.steps, "\n") {
		m := cbmcTraceStateRe.FindStringSubmatch(strings.TrimSpace(step))
		if m == nil || m[3] != thread[1] || !counts(m[1]) {
			continue
		}
		file, ok = m[1], true
		line, _ = strconv.Atoi(m[2])
	}
	return file, line, ok
}

// CBMC statuses are folded only after each property instance is observed.
// A global failure (including an insufficient unwind) prevents sign-off.
func cbmcSiteProperties(output string, table *sites.Table, verified bool) map[string]diag.AssertProperty {
	rows := make(map[string]diag.AssertProperty, len(table.Sites))
	for id, site := range table.Sites {
		rows[id] = diag.AssertProperty{CondText: site.CondText, Status: diag.StatusSkipped}
	}
	incomplete := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		match := cbmcSitePropRe.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		row, exists := rows[match[1]]
		if !exists {
			continue
		}
		row.Instances++
		if match[2] == "FAILURE" {
			row.Status = diag.StatusFail
		} else if match[2] != "SUCCESS" {
			incomplete[match[1]] = true
		}
		rows[match[1]] = row
	}
	for id, row := range rows {
		if verified && row.Instances > 0 && !incomplete[id] && row.Status != diag.StatusFail {
			row.Status = diag.StatusPass
			rows[id] = row
		}
	}
	return rows
}

func cbmcSetupFailure(gate string, err error) gateOutput {
	return gateOutput{
		Gate: diag.GateResult{Name: gate, Status: diag.StatusFail, Summary: err.Error()},
		Diags: []diag.Diagnostic{{
			Gate: gate, Tool: "cbmc", RuleID: "T-L5-SETUP",
			Severity: "error", Message: err.Error(),
		}},
	}
}

func rewriteCBMCRuntime(ctx context.Context, tmpDir, input string, m *contract.Manifest) (string, error) {
	return rewriteCBMCRuntimeWithForm(ctx, tmpDir, input, m, opencode.FormalAssertHalting)
}

func rewriteCBMCRuntimeWithForm(ctx context.Context, tmpDir, input string, m *contract.Manifest, form opencode.FormalAssertForm) (string, error) {
	body, err := os.ReadFile(input)
	if err != nil || !opencode.MayContainAssertions(body) {
		return input, err
	}
	base := filepath.Base(input)
	rel := filepath.ToSlash(filepath.Join("include", base))
	flags := append(cStdArgs(m), "-D__CPROVER__", "-I"+laneIncludeDir(lanes.LaneAnalysis), "-I"+includeDir())
	output, found, err := opencode.FormalAssertFileWithForm(ctx, input, rel, body, flags, m.SiteSalts, form)
	if err != nil || len(found) == 0 {
		return input, err
	}
	for _, site := range found {
		if err := m.AssertSites.Add(site); err != nil {
			return "", err
		}
	}
	staged := filepath.Join(tmpDir, base)
	return staged, os.WriteFile(staged, output, 0600)
}

// cbmcRelFile turns a CBMC-reported path into a slice-relative path when it
// lives inside sliceDir, preserving system header paths as-is.
func cbmcRelFile(path, sliceDir string) string {
	path = strings.TrimSpace(path)
	if path == "" || sliceDir == "" {
		return path
	}
	cleanPath := filepath.Clean(path)
	cleanSlice := filepath.Clean(sliceDir)
	if prefix := strings.TrimSuffix(cleanSlice, string(filepath.Separator)) + string(filepath.Separator); strings.HasPrefix(cleanPath, prefix) {
		return filepath.ToSlash(strings.TrimPrefix(cleanPath, prefix))
	}
	if rel, err := filepath.Rel(cleanSlice, cleanPath); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return path
}

// cbmcProvedIn reports whether the results name a property that holds in one of
// the C files among args (CP 9.13i): an answer that lists nothing is no proof.
// The runtime is among them; a written harness has to do more (checksTheSlice).
func cbmcProvedIn(output string, args []string) bool {
	return cbmcHoldsIn(output, func(file string) bool {
		return slices.ContainsFunc(args, func(arg string) bool {
			return (isCSource(arg) || isCppPath(arg)) && filepath.Base(arg) == filepath.Base(file)
		})
	})
}

// cbmcHoldsIn reports whether the results name a property that holds in a file
// for which own is true.
func cbmcHoldsIn(output string, own func(file string) bool) bool {
	in := false
	for _, line := range strings.Split(output, "\n") {
		if m := cbmcFuncHeaderRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			in = own(m[1])
		} else if in && cbmcHoldsRe.MatchString(line) {
			return true
		}
	}
	return false
}

// silentProof is what a written harness gets that checks nothing (CP 9.13m): the
// only property that holds is one of the runtime, whatever the slice does. A unit
// test that runs as a proof may do that, since what it compares is its exit code.
const silentProof = "This proof checks nothing of the slice: it asserts nothing, and nothing in the slice's own files can fail."

// checksTheSlice reports whether something that holds is about the slice: a property
// in one of its files, a header or the harness among them. Outside Tier 0 t_assert is
// a function of the runtime and has its one property there, whoever calls it, so
// there a file of the slice that calls it counts.
func checksTheSlice(combined string, args []string, sliceDir string, m *contract.Manifest) bool {
	own := sliceOwns(sliceDir, m)
	if cbmcHoldsIn(combined, own) {
		return true
	}
	return !isTier0Manifest(m) && slices.ContainsFunc(args, func(arg string) bool {
		if strings.HasPrefix(arg, "-") || !own(arg) {
			return false
		}
		text, err := os.ReadFile(arg)
		return err == nil && namesFunction(string(text), "t_assert")
	})
}

// sliceOwns tells the slice's own files from those of the runtime, of the model OS
// and of a dependency, also one whose folder lies in the slice's. L5's copy of a
// harness is one of them. A name without a folder is one of the slice's folder.
func sliceOwns(sliceDir string, m *contract.Manifest) func(file string) bool {
	below := func(dir, file string) bool {
		rel, err := filepath.Rel(dir, file)
		return err == nil && filepath.IsLocal(rel)
	}
	return func(file string) bool {
		if filepath.Base(filepath.Dir(file)) == "cbmc-harness" {
			return true
		}
		if !filepath.IsAbs(file) {
			file = filepath.Join(sliceDir, file)
			if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
				return false
			}
		}
		return below(sliceDir, file) && !slices.ContainsFunc(m.ResolvedDeps, func(d contract.ResolvedDep) bool {
			return below(sliceDir, d.Dir) && filepath.Clean(d.Dir) != filepath.Clean(sliceDir) && below(d.Dir, file)
		})
	}
}

// classifyCBMCOutput maps CBMC's exit code and combined output to an honest
// pass, fail (real property failure with file:line), or skip (frontend crash,
// invariant violation, parse error, or unsupported construct). In a Tier 0
// slice (tier0) a front-end failure is a fail, never a skip (CP 8.11d).
func classifyCBMCOutput(gateName string, exitCode int, combined, sliceDir, stdLabel string, unwind int, tier0 bool) (string, string, []diag.Diagnostic) {
	if exitCode == 0 && strings.Contains(combined, "VERIFICATION SUCCESSFUL") {
		if m := cbmcCheckedRe.FindStringSubmatch(combined); m == nil || strings.Trim(m[1], "0") == "" {
			return diag.StatusFail, "CBMC checked no property", []diag.Diagnostic{{
				Gate: gateName, Tool: "cbmc", RuleID: "T-L5-CBMC", Severity: "error",
				Message: "CBMC says VERIFICATION SUCCESSFUL, but not that it checked a property (\"** 0 of N failed\").",
			}}
		}
		return statusRan, fmt.Sprintf("VERIFICATION SUCCESSFUL (%s, unwind=%d)", stdLabel, unwind), nil
	}

	var diags []diag.Diagnostic
	currentFile := ""
	for _, raw := range strings.Split(combined, "\n") {
		trimmed := strings.TrimSpace(raw)
		if fm := cbmcFuncHeaderRe.FindStringSubmatch(trimmed); fm != nil {
			currentFile = cbmcRelFile(fm[1], sliceDir)
			continue
		}
		if pm := cbmcPropFailRe.FindStringSubmatch(raw); pm != nil {
			lineNum, _ := strconv.Atoi(pm[3])
			file := currentFile
			if pm[2] != "" {
				file = cbmcRelFile(pm[2], sliceDir)
			}
			d := diag.Diagnostic{
				Gate:     gateName,
				Tool:     "cbmc",
				RuleID:   "T-L5-CBMC",
				Severity: "error",
				File:     file,
				Line:     lineNum,
				Message:  fmt.Sprintf("Property %s failed at line %s: %s", pm[1], pm[3], strings.TrimSpace(pm[4])),
				Hint:     "Inspect invariants, array bounds, or arithmetic preconditions checked by CBMC.",
			}
			// CP 8.21a: the model OS's resource-balance check.
			if strings.Contains(pm[4], l5HandleLeakRule+":") {
				d.RuleID = l5HandleLeakRule
				d.Hint = "Close every handle on every path before the program ends (Dir 4.13); end with t_os_fini and check its status."
			}
			diags = append(diags, d)
		}
	}
	if len(diags) > 0 {
		return diag.StatusFail, fmt.Sprintf("VERIFICATION FAILED (%s)", stdLabel), diags
	}

	if reason, ok := detectCBMCFrontendSkip(combined, sliceDir, stdLabel); ok {
		if tier0 {
			summary, diags := cbmcFrontendFailure(gateName, reason)
			return diag.StatusFail, summary, diags
		}
		return diag.StatusSkipped, reason, nil
	}

	detail := strings.TrimSpace(combined)
	if detail == "" {
		detail = fmt.Sprintf("cbmc ended with exit code %d and said nothing", exitCode)
	}
	if len(detail) > 2000 {
		detail = detail[len(detail)-2000:]
	}
	summary := fmt.Sprintf("VERIFICATION FAILED (%s)", stdLabel)
	if exitCode == 0 {
		summary = fmt.Sprintf("no verdict from CBMC (%s)", stdLabel)
	}
	return diag.StatusFail, summary, []diag.Diagnostic{{
		Gate:     gateName,
		Tool:     "cbmc",
		RuleID:   "T-L5-CBMC",
		Severity: "error",
		Message:  detail,
	}}
}

// detectCBMCFrontendSkip identifies CBMC frontend invariant violations, parse/
// conversion errors, or unsupported-construct messages and formats an honest
// skip reason naming the construct, its file:line, and the raw CBMC line.
func detectCBMCFrontendSkip(combined, sliceDir, stdLabel string) (string, bool) {
	lower := strings.ToLower(combined)
	isInvariant := strings.Contains(lower, "invariant violation") || strings.Contains(lower, "invariant check failed")
	isParseOrConv := strings.Contains(combined, "PARSING ERROR") ||
		strings.Contains(combined, "CONVERSION ERROR") ||
		strings.Contains(lower, "parse error") ||
		strings.Contains(lower, "syntax error")
	isUnsupported := strings.Contains(lower, "not supported") ||
		strings.Contains(lower, "unsupported") ||
		strings.Contains(lower, "sorry,")

	if !isInvariant && !isParseOrConv && !isUnsupported {
		return "", false
	}

	var loc, construct, rawLine string
	lines := strings.Split(combined, "\n")

	if isInvariant {
		var invLoc, invReason string
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if m := cbmcInvFileRe.FindStringSubmatch(t); m != nil && invLoc == "" {
				invLoc = m[1]
				if rawLine == "" {
					rawLine = t
				}
			}
			if m := cbmcInvReasonRe.FindStringSubmatch(t); m != nil && invReason == "" {
				invReason = strings.TrimSpace(m[1])
				rawLine = t
			}
		}
		if invLoc != "" {
			loc = invLoc
		}
		if invReason != "" {
			construct = "frontend invariant violation: " + invReason
		} else {
			construct = "frontend invariant violation"
		}
	}

	// Prefer a source-file location ("file <path> line <N>: ...") if present.
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if m := cbmcFileLineRe.FindStringSubmatch(t); m != nil {
			loc = fmt.Sprintf("%s:%s", cbmcRelFile(m[1], sliceDir), m[2])
			construct = strings.TrimSpace(m[3])
			rawLine = t
			break
		}
	}
	if loc == "" {
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if t == "" {
				continue
			}
			tl := strings.ToLower(t)
			if strings.Contains(tl, "error") || strings.Contains(tl, "unsupported") || strings.Contains(tl, "not supported") || strings.Contains(tl, "sorry,") {
				if m := cbmcColonLocRe.FindStringSubmatch(t); m != nil {
					loc = fmt.Sprintf("%s:%s", cbmcRelFile(m[1], sliceDir), m[2])
					construct = strings.TrimSpace(m[3])
					rawLine = t
					break
				}
			}
		}
	}
	if rawLine == "" {
		for _, l := range lines {
			t := strings.TrimSpace(l)
			tl := strings.ToLower(t)
			if strings.Contains(tl, "parsing error") || strings.Contains(tl, "conversion error") ||
				strings.Contains(tl, "invariant") || strings.Contains(tl, "not supported") ||
				strings.Contains(tl, "unsupported") || strings.Contains(tl, "sorry,") {
				rawLine = t
				if construct == "" {
					construct = t
				}
				break
			}
		}
	}
	// Guard against misclassifying CLI/option errors ("unsupported option") as
	// source-construct skips: the unsupported-only branch requires a parsed file:line.
	if !isInvariant && !isParseOrConv && loc == "" {
		return "", false
	}
	if rawLine == "" {
		for _, l := range lines {
			if t := strings.TrimSpace(l); t != "" {
				rawLine = t
				break
			}
		}
	}
	if construct == "" {
		construct = "unsupported construct"
	}
	if len(rawLine) > 160 {
		rawLine = rawLine[:160] + "..."
	}
	if loc != "" {
		return fmt.Sprintf("skipped (%s: %s at %s; raw: %s)", stdLabel, construct, loc, rawLine), true
	}
	return fmt.Sprintf("skipped (%s: %s; raw: %s)", stdLabel, construct, rawLine), true
}

// cbmcFrontendFailure turns a CBMC front-end skip reason into the failure a
// Tier 0 slice gets instead (CP 8.11d, Andrew 2026-12-14): Tier 0 code is
// plain C89 that every earlier gate accepted, so a front end that cannot read
// it leaves the slice without a proof, and that must not pass as a skip. The
// honest skip stays for the C++ and GNU tiers and adopted code (CP 4.6c).
func cbmcFrontendFailure(gateName, reason string) (string, []diag.Diagnostic) {
	detail := strings.TrimSuffix(strings.TrimPrefix(reason, "skipped ("), ")")
	return "front-end failure (" + detail + ")", []diag.Diagnostic{{
		Gate:     gateName,
		Tool:     "cbmc",
		RuleID:   "T-L5-CBMC-FRONTEND",
		Severity: "error",
		Message:  "CBMC could not read this Tier 0 slice, so nothing was proved: " + detail,
	}}
}

// isTier0Manifest reports whether m is a Tier 0 (portable) slice; adopted
// code with no declared tier is not.
func isTier0Manifest(m *contract.Manifest) bool {
	return m.EffectiveCompliance() == contract.CompliancePortable
}

// RunLayer5 executes all configured formal verifiers for the slice.
func RunLayer5(ctx context.Context, sliceDir string, m *contract.Manifest) ([]diag.GateResult, []diag.Diagnostic) {
	verifiers := []FormalVerifier{&CBMCVerifier{}}
	gates := make([]diag.GateResult, 0, len(verifiers))
	var diags []diag.Diagnostic
	for _, vf := range verifiers {
		out := settled(vf.Name(), sliceDir, m, func() gateOutput { return vf.Verify(ctx, sliceDir, m) })
		if out.Gate.Functions == nil && envcfg.L5OnlyProgram() == "" {
			out = functionProofs(ctx, sliceDir, m, nil, out)
		}
		gates = append(gates, out.Gate)
		diags = append(diags, out.Diags...)
	}
	return gates, diags
}

// runCBMCWithAsm runs the CBMC check through goto-cc and goto-instrument so the
// slice's assembly symbols get bodies made from their frames (CP 3.4, 9.14a). args is the direct
// cbmc argument list: front-end flags first, then check flags, then inputs.
// cbmcValueOptions are the cbmc options L5 passes that take a value: the
// value stays with its option among the check arguments, never an input.
// CP 8.21a added --function and --unwindset (l5BalanceArgs).
var cbmcValueOptions = map[string]bool{"--object-bits": true, "--unwind": true, "--unwindset": true, "--function": true, "--cover": true, l5CellsOption: true}

// l5CellsOption (CP 9.13m): CBMC follows an array of up to l5Cells elements
// cell by cell, and a longer one as a whole. In a whole array it no longer
// knows a constant once any cell was written, so a buffer of 128 known bytes
// (its own limit is 64) made a proof ten times as long. The number changes
// how the array is written down for the solver, never what is asked.
const (
	l5CellsOption = "--max-field-sensitivity-array-size"
	l5Cells       = "256"
)

// splitAsmCBMCArgs splits one L5 program's cbmc arguments for the goto-cc
// pipeline: the front end's options (language, -D, -I), cbmc's check
// options, and the input files.
func splitAsmCBMCArgs(args []string) (front, checks, inputs []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--c89", a == "--c99", a == "--c11", a == "--c23":
			front = append(front, "-std="+strings.TrimPrefix(a, "--"))
		case a == "--cpp11":
			front = append(front, "-std=c++11")
		case a == "--gcc":
			// goto-cc is already a gcc driver; omit --gcc from cbmc check args.
		case strings.HasPrefix(a, "-D"), strings.HasPrefix(a, "-I"):
			front = append(front, a)
		case cbmcValueOptions[a] && i+1 < len(args):
			checks = append(checks, a, args[i+1])
			i++
		case strings.HasPrefix(a, "--"):
			checks = append(checks, a)
		default:
			inputs = append(inputs, a)
		}
	}
	return front, checks, inputs
}

func runCBMCWithAsm(ctx context.Context, gate, sliceDir, tmpDir, stdLabel string, args []string, asm assembly, tier0 bool) (cmdResult, *gateOutput) {
	front, _, inputs := splitAsmCBMCArgs(args)
	setupFail := func(tool, summary string, r cmdResult) *gateOutput {
		return &gateOutput{
			Gate: diag.GateResult{Name: gate, Status: diag.StatusFail, DurationMs: r.Duration.Milliseconds(), Summary: summary},
			Diags: []diag.Diagnostic{{
				Gate: gate, Tool: tool, RuleID: "T-L5-SETUP",
				Severity: "error", Message: r.words(r.Stdout + "\n" + r.Stderr),
			}},
		}
	}
	gb, r := buildGoto(ctx, tmpDir, front, inputs, false)
	if r.ExitCode != 0 {
		if reason, ok := detectCBMCFrontendSkip(r.Stdout+"\n"+r.Stderr, sliceDir, stdLabel); ok {
			if tier0 {
				summary, diags := cbmcFrontendFailure(gate, reason)
				return r, &gateOutput{
					Gate:  diag.GateResult{Name: gate, Status: diag.StatusFail, DurationMs: r.Duration.Milliseconds(), Summary: summary},
					Diags: diags,
				}
			}
			return r, &gateOutput{
				Gate: diag.GateResult{Name: gate, Status: diag.StatusSkipped, DurationMs: r.Duration.Milliseconds(), Summary: reason},
			}
		}
		return r, setupFail("goto-cc", "goto-cc failed", r)
	}
	r, problem, err := asm.build(ctx, tmpDir, gb, asmGotoProgram(tmpDir), front, slices.ContainsFunc(inputs, isCppPath))
	switch {
	case problem != nil:
		d := asm.finding(gate, sliceDir, problem)
		return r, &gateOutput{
			Gate:  diag.GateResult{Name: gate, Status: diag.StatusFail, DurationMs: r.Duration.Milliseconds(), Summary: "the proof does not know what " + problem.at.name + " may write"},
			Diags: []diag.Diagnostic{d},
		}
	case err != nil:
		return r, setupFail("goto-instrument", err.Error(), r)
	}
	return runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", asmCheckArgs(tmpDir, args)...), nil
}

// asmGotoProgram is the goto program runCBMCWithAsm checks: the slice with a
// body for each assembly function that it calls.
func asmGotoProgram(tmpDir string) string { return filepath.Join(tmpDir, "slice-asm.gb") }

// asmCheckArgs is the cbmc command line of that check: the check options of
// args with the goto program as the only input.
func asmCheckArgs(tmpDir string, args []string) []string {
	_, checks, _ := splitAsmCBMCArgs(args)
	return append(checks, asmGotoProgram(tmpDir))
}

// cbmcVerifyHooks are the runtime hooks whose CBMC bodies live in
// include/tartarus_runtime_verify.c (CP 5.12).
var cbmcVerifyHooks = []string{"t_assert_fail", "t_emit_u32", "t_emit_i32", "t_nondet_u32", "t_nondet_u8"}

// cbmcRuntimeInputs stages L5's private runtime copy (CP 5.12):
// tartarus_runtime.c without the native bodies of cbmcVerifyHooks, and
// tartarus_runtime_verify.c with tartarus_cprover.h injected as its first
// line. The injection lives only in this staged copy, never in the committed
// file, so Tier 0 source never sees either. (CBMC 6.6 lists --include but
// parses its operand as an input file, so the header is injected in the copy.)
func cbmcRuntimeInputs(tmpDir string) ([]string, error) {
	body, err := os.ReadFile(runtimeSourcePath())
	if err != nil {
		return nil, err
	}
	stripped, err := stripCFunctionDefs(body, cbmcVerifyHooks)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", runtimeSourcePath(), err)
	}
	verify, err := os.ReadFile(filepath.Join(includeDir(), "tartarus_runtime_verify.c"))
	if err != nil {
		return nil, err
	}
	dir := cbmcRuntimeDir(tmpDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	staged := filepath.Join(dir, filepath.Base(runtimeSourcePath()))
	if err := os.WriteFile(staged, stripped, 0o600); err != nil {
		return nil, err
	}
	stagedVerify := filepath.Join(dir, "tartarus_runtime_verify.c")
	injected := cproverIncludeLine() + string(verify)
	if err := os.WriteFile(stagedVerify, []byte(injected), 0o600); err != nil {
		return nil, err
	}
	return []string{staged, stagedVerify}, nil
}

// l5HandleLeakRule is the rule of a failed balance check.
const l5HandleLeakRule = "T-L5-HANDLE-LEAK"

// l5BalanceArgs start an L5 program that proves against the model OS at
// the model's tartarus_l5_entry, which runs the program's main (renamed)
// and then asserts that every file it opened is closed (CP 8.21a). The
// API-boundary harness keeps its own main.
var l5BalanceArgs = []string{"-Dmain=tartarus_l5_program", "--function", "tartarus_l5_entry"}

// osModelInputs stages the nondeterministic OS of L5 (CP 7.12,
// include/tartarus_cbmc_os.c, tartarus_cprover.h injected) for a variant
// whose lane has os_backend=posix and whose inputs link core/t_os's posix
// backend (t_os_posix.c, in the slice or a dependency): that backend then
// proves against an OS that may answer anything instead of CBMC's library
// models. Every other variant keeps CBMC's models and gets nothing.
func osModelInputs(tmpDir, lane string, inputs []string) ([]string, error) {
	l, ok := lanes.Get(lane)
	if !ok || l.OSBackend != lanes.OSPosix {
		return nil, nil
	}
	if !slices.ContainsFunc(inputs, func(p string) bool {
		return filepath.Base(p) == "t_os_posix.c"
	}) {
		return nil, nil
	}
	body, err := os.ReadFile(filepath.Join(includeDir(), "tartarus_cbmc_os.c"))
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(tmpDir, "cbmc-os")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	staged := filepath.Join(dir, "tartarus_cbmc_os.c")
	if err := os.WriteFile(staged, []byte(cproverIncludeLine()+string(body)), 0o600); err != nil {
		return nil, err
	}
	return []string{staged}, nil
}

// cproverHeaderPath is the toolchain-injected CBMC verification header.
func cproverHeaderPath() string {
	return filepath.Join(includeDir(), "tartarus_cprover.h")
}

func cproverIncludeLine() string {
	return "#include \"" + filepath.ToSlash(cproverHeaderPath()) + "\"\n"
}

// cbmcHarnessInputs stages L5's private copy of every C formal harness with
// tartarus_cprover.h injected (CP 6.1), so harnesses get the nondet and
// assume helpers without naming the header. A #line directive keeps CBMC's
// file and line reports on the original harness. Other harnesses (C++) are
// passed through unchanged. The returned -I flags name each staged
// harness's original directory, so its quoted includes of sibling headers
// still resolve from the private copy.
func cbmcHarnessInputs(tmpDir string, harnesses []string) ([]string, []string, error) {
	dir := filepath.Join(tmpDir, "cbmc-harness")
	out := make([]string, 0, len(harnesses))
	var incs []string
	for i, harness := range harnesses {
		if filepath.Ext(harness) != ".c" {
			out = append(out, harness)
			continue
		}
		body, err := os.ReadFile(harness)
		if err != nil {
			return nil, nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, nil, err
		}
		if inc := "-I" + filepath.Dir(harness); !slices.Contains(incs, inc) {
			incs = append(incs, inc)
		}
		staged := filepath.Join(dir, fmt.Sprintf("%d-%s", i, filepath.Base(harness)))
		injected := cproverIncludeLine() + "#line 1 " + strconv.Quote(filepath.ToSlash(harness)) + "\n" + string(body)
		if err := os.WriteFile(staged, []byte(injected), 0o600); err != nil {
			return nil, nil, err
		}
		out = append(out, staged)
	}
	return out, incs, nil
}

// stripCFunctionDefs removes each named function definition from src. A
// definition starts at a column-0 line naming the function before its
// parameter list, followed by a column-0 "{" line, and ends at the next
// column-0 "}" line; every name must be found exactly once.
func stripCFunctionDefs(src []byte, names []string) ([]byte, error) {
	lines := strings.SplitAfter(string(src), "\n")
	drop := make([]bool, len(lines))
	for _, name := range names {
		found := 0
		for i, line := range lines {
			if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '/' || line[0] == '#' ||
				strings.Contains(line, ";") || !strings.Contains(line, " "+name+"(") && !strings.Contains(line, "*"+name+"(") {
				continue
			}
			if i+1 >= len(lines) || strings.TrimRight(lines[i+1], "\r\n") != "{" {
				return nil, fmt.Errorf("%s at line %d is not a one-line signature followed by a column-0 \"{\"", name, i+1)
			}
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimRight(lines[j], "\r\n") == "}" {
					end = j
					break
				}
			}
			if end < 0 {
				return nil, fmt.Errorf("definition of %s has no closing brace", name)
			}
			for k := i; k <= end; k++ {
				drop[k] = true
			}
			found++
		}
		if found != 1 {
			return nil, fmt.Errorf("expected one definition of %s, found %d", name, found)
		}
	}
	var out strings.Builder
	for i, line := range lines {
		if !drop[i] {
			out.WriteString(line)
		}
	}
	return []byte(out.String()), nil
}
