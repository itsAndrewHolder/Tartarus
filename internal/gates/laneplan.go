package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const (
	coreLockGate   = "L0-core-lock-verify"
	dosGate        = "L2-dos"
	coverageGate   = "L4-coverage"
	diffGate       = "L4-diff-exec"
	analyzerGate   = "L4-gcc-analyzer"
	proofGate      = "L5-cbmc"
	quarantineSkip = "skipped (foreign_quarantine thin shell)"
	noProgramSkip  = "skipped (no test program selected on this lane)"
	noHarnessSkip  = "skipped (concurrent hosted slice without formal_harnesses)"
	noMingwCxxSkip = "x86_64-w64-mingw32-g++ not installed in image"
	measurement    = "measurement only: "
)

// lanePlans says what each gate outside Layer 1 has to look at (CP 9.13i), by
// the rules of layer1Plans: from the manifest and the slice's files, before a
// tool starts. A gate that the slice does not have is not in it. The host asks
// for a stored result and the runner for a new one, so nothing here may depend
// on where a slice or its dependencies lie.
func lanePlans(sliceDir string, m *contract.Manifest, sdk bool) map[string]gatePlan {
	plans := map[string]gatePlan{}
	for gate, plan := range lanePlanners(sliceDir, m, sdk) {
		plans[gate] = plan()
	}
	return plans
}

// settled runs one gate of lanePlans against the plan that the slice gives it.
func settled(gate, sliceDir string, m *contract.Manifest, run func() gateOutput) gateOutput {
	plan, ok := lanePlanners(sliceDir, m, sdkPresent())[gate]
	if !ok {
		return gatePlan{}.concluded(gate, run)
	}
	return plan().concluded(gate, run)
}

func lanePlanners(sliceDir string, m *contract.Manifest, sdk bool) map[string]func() gatePlan {
	tier := m.EffectiveCompliance()
	quarantined := m.Triage == "foreign_quarantine"
	plans := map[string]func() gatePlan{
		coreLockGate: func() gatePlan { return coreLockPlan(sliceDir) },
	}
	if m.ExecOracle != nil {
		plans[execOracleGateName] = func() gatePlan { return execOraclePlan(sliceDir, m) }
	}
	// add enters a gate that a tier or a quarantined slice may leave out.
	add := func(gate string, plan func() gatePlan) {
		plans[gate] = func() gatePlan {
			if cell := Classify(gate, tier); tier != contract.CompliancePortable && cell.Mode == ModeSkip {
				return idlePlan(cell.Reason)
			}
			if quarantined {
				return idlePlan(quarantineSkip)
			}
			return plan()
		}
	}

	add(dosGate, func() gatePlan { return dosPlan(sliceDir, m) })
	add(sparc32Gate(m), func() gatePlan {
		lane := lanes.LaneSPARCUser
		if m.Env == "freestanding" {
			lane = lanes.LaneLeon3Bare
		}
		return programPlan(sliceDir, m, lane, "sparc")
	})
	if contract.IsCxxTier(tier) { // its report names both, and runs neither
		for _, gate := range []string{"L3-sparc-leon3", "L3-sparc-user"} {
			add(gate, func() gatePlan { return idlePlan(gateNotForSliceReason) })
		}
	}
	add(sparc64UserGate, func() gatePlan {
		if m.Env == "freestanding" {
			return idlePlan(sparc64FreestandingReason)
		}
		return programPlan(sliceDir, m, lanes.LaneSPARC64User, "sparc64")
	})
	add(kernelGate, func() gatePlan { return kernelPlan(sliceDir, m) })

	native := func() gatePlan { return programPlan(sliceDir, m, lanes.LaneX8664GCC, "x86_64") }
	builds := layer4ProfilesFor(m)
	if m.Concurrency == "concurrent" {
		builds = append(builds, buildProfile{Gate: "L4-tsan"})
	}
	for _, p := range builds {
		if quarantined && quarantineBuilds[p.Gate] {
			// One program holds every test.
			plans[p.Gate] = func() gatePlan { return planOf([]string{"program " + strings.Join(cleanItems(m.Tests), "+")}, "") }
			continue
		}
		add(p.Gate, native)
	}
	add(coverageGate, func() gatePlan {
		plan := native()
		if !plan.idle {
			for _, f := range sliceSourcePaths(sliceDir, m, lanes.LaneX8664Clang) {
				plan.items = append(plan.items, "source "+sliceItem(sliceDir, f))
			}
		}
		return plan.sorted()
	})
	add(lanes.GateWinLLP64, func() gatePlan { return windowsPlan(sliceDir, m) })
	add(spillGate, func() gatePlan {
		out, applies := spillApplies(m)
		switch {
		case applies && noAsmFor(sliceDir, m, lanes.LaneX8664GCC):
			return openPlan(noVariantSkip("x86_64"))
		case !applies && len(out.Diags) == 0:
			return idlePlan(out.Gate.Summary)
		}
		return planOf(spillRunNames(m), "")
	})
	if !quarantined {
		add(asmCheckGate, func() gatePlan { return asmCheckPlan(sliceDir, m) })
	}
	if len(m.NegativeProbes) > 0 {
		add(NegProbeGate, func() gatePlan {
			var ids []string
			for _, p := range m.NegativeProbes {
				ids = append(ids, "probe "+p.ID)
			}
			return planOf(ids, "")
		})
	}
	if isGNUTier(tier) && !quarantined {
		add(analyzerGate, func() gatePlan {
			return filePlan("", itemsOf(sliceDir, sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC)), m.Tests)
		})
	}
	plans[sizeGate] = func() gatePlan {
		var items []string
		for _, lane := range SizeLanes(sliceDir, m, sdk) {
			items = append(items, sizeItem(lane))
		}
		plan := planOf(items, "no lane builds a program of the slice")
		plan.idle = len(items) == 0
		return plan
	}
	add(diffGate, func() gatePlan { return diffPlan(sliceDir, m) })
	add(proofGate, func() gatePlan { return proofPlan(m) })
	return plans
}

// quarantineBuilds are the Layer 4 gates of a quarantined slice.
var quarantineBuilds = map[string]bool{
	"L4-gcc-O0": true, "L4-gcc-O2": true, "L4-clang-O0": true, "L4-clang-O2": true, "L4-asan-ubsan": true, "L4-tsan": true,
}

func (p gatePlan) sorted() gatePlan {
	slices.Sort(p.items)
	return p
}

func itemsOf(sliceDir string, paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, sliceItem(sliceDir, p))
	}
	return out
}

// treeItem names a file of the slice or of a dependency, which lies elsewhere
// in the sandbox than on the host.
func treeItem(sliceDir string, m *contract.Manifest, path string) string {
	for _, d := range m.ResolvedDeps {
		if rel := sliceItem(d.Dir, path); !filepath.IsAbs(rel) && rel != filepath.ToSlash(filepath.Clean(path)) {
			return d.Name + ":" + rel
		}
	}
	return sliceItem(sliceDir, path)
}

// programItem names a test program by its tests.
func programItem(sliceDir string, p testProgram) string {
	return "program " + strings.Join(itemsOf(sliceDir, p.tests), "+")
}

// noAsmFor says that the slice has assembly, but none for the CPU of lane.
func noAsmFor(sliceDir string, m *contract.Manifest, lane string) bool {
	return hasAsm(m) && len(laneAsmPaths(sliceDir, m, lane)) == 0
}

// noVariantSkip is the reason of a lane for whose CPU the slice's assembly has
// no version (CP 3.4).
func noVariantSkip(arch string) string { return "skipped (no " + arch + " variant)" }

// programPlan is every test program of a lane, or why it has none.
func programPlan(sliceDir string, m *contract.Manifest, lane, arch string) gatePlan {
	if noAsmFor(sliceDir, m, lane) {
		return openPlan(noVariantSkip(arch))
	}
	var items []string
	for _, p := range testPrograms(sliceDir, m, lane) {
		items = append(items, programItem(sliceDir, p))
	}
	plan := planOf(items, noProgramSkip)
	plan.idle = len(items) == 0
	return plan
}

// dosItems are the two runs of a program on DOS. Which programs are too large
// for 16 bits only the compiler knows, so its answer counts as the look.
func dosItems(program string) (bits16, bits32 string) {
	return "16-bit " + program + ", or its refusal as too large", "32-bit " + program
}

func dosPlan(sliceDir string, m *contract.Manifest) gatePlan {
	for _, lane := range []string{lanes.LaneDOS16, lanes.LaneDOS32} {
		if noAsmFor(sliceDir, m, lane) && !hasLaneCBackend(m, lane) {
			// CP 3.4: Open Watcom cannot assemble GNU `.S`; DOS needs a `.asm`
			// variant or a C backend selected on its asm_arch (CP 9.5, A1), in
			// both conventions, because the gate runs both (CP 9.14).
			return openPlan(noVariantSkip("dos"))
		}
	}
	if dosSkippedForConcurrentHosted(m) {
		return idlePlan("skipped (concurrent hosted slice requires POSIX threads)")
	}
	var items []string
	for _, p := range testPrograms(sliceDir, m, lanes.LaneDOS16) {
		bits16, bits32 := dosItems(programItem(sliceDir, p))
		items = append(items, bits16, bits32)
	}
	plan := planOf(items, noProgramSkip)
	plan.idle = len(items) == 0
	return plan
}

func kernelItem(row lanes.Lane, program string) string { return row.Name + " " + program }

func kernelPlan(sliceDir string, m *contract.Manifest) gatePlan {
	rows := kernelRows(m)
	if len(rows) == 0 {
		return idlePlan(kernelNoOSReason)
	}
	var items, unmet, none []string
	for _, row := range rows {
		plan := programPlan(sliceDir, m, row.Name, row.AsmArch)
		if plan.idle {
			none = append(none, row.Name+": "+plan.none)
			for _, why := range plan.unmet {
				unmet = append(unmet, row.Name+": "+why)
			}
		}
		for _, program := range plan.items {
			items = append(items, kernelItem(row, program))
		}
	}
	plan := planOf(items, strings.Join(none, "; "))
	plan.idle, plan.unmet = len(items) == 0, unmet
	return plan
}

// windowsItem is a file that a compiler reads for Windows.
func windowsItem(lane, file string) string { return lane + " " + file }

func windowsPlan(sliceDir string, m *contract.Manifest) gatePlan {
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		return openPlan(noMingwCxxSkip) // TestImageHasNoWindowsCxx
	}
	if windowsHasNoSource(sliceDir, m) {
		return openPlan(noVariantSkip("win-llp64"))
	}
	var items []string
	for _, lane := range []string{lanes.LaneWinLLP64MinGW, lanes.LaneWinLLP64ClangCL} {
		files := sliceSourcePaths(sliceDir, m, lane)
		if lane == lanes.LaneWinLLP64MinGW && m.Concurrency != "concurrent" {
			files = append(files, selectedTestPaths(sliceDir, m, lane)...)
		}
		for _, f := range files {
			items = append(items, windowsItem(lane, sliceItem(sliceDir, f)))
		}
	}
	return planOf(items, "no source and no test is built for Windows")
}

// asmItem is a file whose machine code for one lane is read.
func asmItem(lane, file string) string { return lane + " " + file }

func asmCheckPlan(sliceDir string, m *contract.Manifest) gatePlan {
	var items []string
	for _, src := range asmCheckInputs(sliceDir, m) {
		raw, err := os.ReadFile(src)
		if err == nil && !asmCallsChecked(m, src) && !hotMarkRe.Match(raw) {
			continue
		}
		for _, lane := range asmCheckLanes(m) {
			if sourcePathOnLane(sliceDir, m, src, lane) {
				items = append(items, asmItem(lane, treeItem(sliceDir, m, src)))
			}
		}
	}
	for _, src := range landingSources(sliceDir, m) {
		items = append(items, landingItem(treeItem(sliceDir, m, src)))
	}
	return planOf(items, "no @tartarus-hot function, no x86_64 assembly, and only Tier 0 has its other code read")
}

// sizeItem is the row of a lane; DOS has one for either mode.
func sizeItem(lane string) string {
	if lane == lanes.LaneDOS16 || lane == lanes.LaneDOS32 {
		return "size on dos"
	}
	return "size on " + lane
}

// diffRun names a run of a program in the comparison. What DOS has no 16-bit
// run of was too large for it: L2-dos runs 32 bits only then, or after it.
func diffRun(program, gate, arch string) string {
	if arch == lanes.LaneDOS16 {
		arch += " (or too large for it)"
	}
	return strings.TrimPrefix(program+": "+gate+" on "+arch, ": ")
}

// diffPlan is every run that prints a trace, of each program that has two or
// more of them to compare. The names of the runs are those of the lanes' own
// plans.
func diffPlan(sliceDir string, m *contract.Manifest) gatePlan {
	runs := map[string][]string{}
	var order []string
	add := func(gate, arch, lane string) {
		for _, p := range testPrograms(sliceDir, m, lane) {
			if _, ok := runs[p.label]; !ok {
				order = append(order, p.label)
			}
			runs[p.label] = append(runs[p.label], diffRun(p.label, gate, arch))
		}
	}
	planners := lanePlanners(sliceDir, m, false)
	idle := func(gate string) bool { return planners[gate]().idle }
	for _, p := range layer4ProfilesFor(m) {
		if p.RecordTrace && !idle(p.Gate) {
			add(p.Gate, p.Arch, lanes.LaneX8664GCC)
		}
	}
	if !idle(dosGate) {
		add(dosGate, lanes.LaneDOS16, lanes.LaneDOS16)
		add(dosGate, lanes.LaneDOS32, lanes.LaneDOS16)
	}
	if gate := sparc32Gate(m); !idle(gate) && m.Env == "freestanding" {
		add(gate, leon3Arch, lanes.LaneLeon3Bare)
	} else if !idle(gate) {
		add(gate, sparcUser32.arch, lanes.LaneSPARCUser)
	}
	if !idle(sparc64UserGate) {
		add(sparc64UserGate, sparcUser64.arch, lanes.LaneSPARC64User)
	}
	if !idle(kernelGate) {
		for _, row := range kernelRows(m) {
			if !programPlan(sliceDir, m, row.Name, row.AsmArch).idle {
				add(kernelGate, row.Kernel.TraceArch, row.Name)
			}
		}
	}
	// A unit of an adopted project has no lock, and no legacy program of its own.
	silentLock := false
	if lock, err := contract.LoadLock(sliceDir); err == nil && (m.Mode == contract.ModeBrownfield || len(lock.OracleDiffLines) > 0) {
		silentLock = len(lock.OracleDiffLines) == 0
		runs[""] = append(runs[""], diffRun("", oracleTraceGate, oracleTraceArch))
		if !slices.Contains(order, "") {
			order = append(order, "")
		}
	}

	var items, unmet []string
	for _, program := range order {
		// A lock without an event fails (compareRuns), whatever else runs.
		if len(runs[program]) < 2 && !(program == "" && silentLock) {
			unmet = append(unmet, runs[program][0]+" is its only run, so nothing compares it")
			continue
		}
		items = append(items, runs[program]...)
	}
	plan := planOf(items, "no lane runs a test program")
	plan.unmet = unmet
	if plan.idle = len(items) == 0; plan.idle && len(unmet) > 0 {
		plan.none = strings.Join(unmet, "; ")
	}
	return plan
}

// proofItem is one program of L5: a harness with the sources of one backend.
func proofItem(harness, backend string) string { return harness + " with backend " + backend }

// noProofHarness: L5 cannot use the tests of a concurrent hosted slice as
// harnesses, so without a formal harness it has only the programs that it makes.
func noProofHarness(m *contract.Manifest) bool {
	return len(m.FormalHarnesses) == 0 && m.Env == "hosted" && m.Concurrency == "concurrent"
}

func proofPlan(m *contract.Manifest) gatePlan {
	items := []string{everyInputItem}
	if !noProofHarness(m) {
		for _, p := range l5Names(m) {
			items = append(items, proofItem(p.harness, p.backend))
		}
	}
	plan := planOf(items, "")
	if noProofHarness(m) {
		plan.unmet = []string{noHarnessSkip}
	}
	switch {
	case envcfg.L5OnlyProgram() != "": // scripts/measure-assert-forms.sh
		plan.excuse = measurement
	case noProofHarness(m):
		plan.excuse = noHarnessSkip
	case !isTier0Manifest(m): // CP 8.11d, Andrew 2026-12-14
		plan.excuse = "skipped ("
	}
	return plan
}

func coreLockPlan(sliceDir string) gatePlan {
	lock, err := contract.LoadLock(sliceDir)
	if err != nil {
		return planOf([]string{contract.LockFilename + ", which cannot be read"}, "")
	}
	return planOf([]string{coreLockItem(len(lock.TestHashes), len(lock.FormalHashes), len(lock.DepLocks), lock.LockDigest)}, "")
}

func coreLockItem(tests, formal, deps int, digest string) string {
	return fmt.Sprintf("a lock of %d tests, %d formal harnesses and %d dependencies with digest %s", tests, formal, deps, digest)
}

func execOraclePlan(sliceDir string, m *contract.Manifest) gatePlan {
	cases, err := execOracleCaseDirs(sliceDir, m.ExecOracle.CorpusDir)
	if err != nil {
		return planOf([]string{"the corpus, which cannot be read"}, "")
	}
	items := make([]string, len(cases))
	for i, c := range cases {
		items[i] = "case " + c
	}
	return planOf(items, "")
}
