package gates

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/stamp"
)

// layer1Plans says what each Layer 1 gate of the slice has to look at (CP
// 9.13h). It reads the manifest and the slice's files and nothing a tool made,
// and it does not share the lists the gates build their command lines from
// (layer1Input): a file one of them forgets is then missing in the account.
// Which lanes a slice with several backends has, and which a static check is
// compiled on, is the selection every build asks (backendVariants,
// staticCheckLanes); a source it gives to no lane stays in the plan by name.
//
// sdk says whether the Windows SDK is there, which adds a lane to the static
// checks; the host asks this for a stored result, the runner for a new one.
func layer1Plans(sliceDir string, m *contract.Manifest, sdk, assertFixes bool) map[string]gatePlan {
	var cSources, asmSources []string
	for _, s := range m.AllSources() {
		if contract.IsAsmSource(s) {
			asmSources = append(asmSources, s)
		} else {
			cSources = append(cSources, s)
		}
	}
	const noC = "the slice has no C source"
	shipped := slices.Concat([]string{m.Header}, m.AllSources(), m.GeneratedHeaders())
	named := slices.Concat(shipped, m.Tests)
	proofsAndBenches := slices.Concat(m.FormalHarnesses, m.Benches)
	// A private header stands in no list of the manifest: the sources name it.
	every := withIncluded(sliceDir, m, slices.Concat(named, m.SpillFiles(), m.FormalModels, proofsAndBenches))
	var searched []string // for hidden characters, whatever the tier (CP 9.15)
	for _, f := range cleanItems(hiddenTextFiles(sliceDir, m)) {
		searched = append(searched, hiddenItem+f)
	}
	if m.Triage == "foreign_quarantine" {
		shell := slices.Clone(cSources)
		if m.EffectiveForeignDialect() != "c++17" && !m.HasCppSources() {
			shell = append(shell, m.Tests...)
		}
		return map[string]gatePlan{
			"L1-gcc":              filePlan(noC, cSources),
			"L1-clang":            filePlan(noC, cSources),
			"L1-quarantine-shell": planOf(append(cleanItems(shell), searched...), noC),
		}
	}

	tier := m.EffectiveCompliance()
	portable := tier == contract.CompliancePortable
	compiled := slices.Concat(cSources, m.Tests, m.SpillLintFiles(), m.FormalModels)

	suppressible := cleanItems(every)
	for _, f := range every { // nobody can say which file that is
		raw, _ := os.ReadFile(filepath.Join(sliceDir, f))
		_, computed := includesOf(string(raw))
		for _, operand := range computed {
			suppressible = append(suppressible, "what #include "+operand+" in "+sliceItem("", f)+" names")
		}
	}

	plans := map[string]gatePlan{
		"L1-gcc":            filePlan(noC, compiled),
		"L1-clang":          filePlan(noC, compiled),
		"L1-c23-forward":    filePlan(noC, compiled),
		"L1-clang-tidy":     filePlan(noC, cSources),
		"L1-cppcheck-misra": cppcheckPlan(sliceDir, m, cSources, noC),
		"L1-no-suppress":    planOf(suppressible, ""),
		StampJustifiedGate:  stampPlan(sliceDir, m, compiled),
	}
	for _, gate := range []string{"L1-gcc", "L1-clang", "L1-c23-forward"} {
		plan := plans[gate]
		plan.reads = slices.Compact(slices.Sorted(slices.Values(cleanItems(every))))
		plans[gate] = plan
	}
	for _, gate := range []string{"L1-c23-forward", "L1-cppcheck-misra"} {
		if cell := Classify(gate, tier); contract.IsCxxTier(tier) || gate == "L1-cppcheck-misra" && cell.Mode == ModeSkip {
			plans[gate] = idlePlan(cell.Reason)
		}
	}

	lint := slices.Concat(compiled, m.FormalHarnesses)
	if assertFixes { // the harnesses are in the same run then
		lint = append(lint, m.Benches...)
	}
	items := append(cleanItems(lint), searched...)
	if portable || isKernelProfile(m) {
		texts := withIncluded(sliceDir, m, named)
		if portable {
			texts = append(texts, proofsAndBenches...)
		}
		for _, f := range cleanItems(texts) {
			items = append(items, "text:"+f)
		}
	}
	for _, lane := range staticCheckLanesWith(m, sdk) {
		if _, indices := staticCheckProbe(sliceDir, m, lane); len(indices) > 0 {
			items = append(items, "static_checks:"+lane.Name)
		}
	}
	for i, check := range m.StaticChecks { // the SDK's lane is one that some machine has
		if !slices.ContainsFunc(staticCheckLanesWith(m, true), func(l lanes.Lane) bool { return l.Matches(check.When) }) {
			items = append(items, fmt.Sprintf("static_checks[%d], whose \"when\" fits no lane of the slice", i))
		}
	}
	plans["L1-tartarus-lint"] = planOf(items, noC)

	isolated := cleanItems(asmSources)
	for _, t := range m.TreeSources {
		isolated = append(isolated, "tree:"+t)
	}
	if portable { // only Tier 0 forbids assembly inside C
		isolated = append(isolated, cleanItems(slices.DeleteFunc(slices.Clone(every), contract.IsAsmSource))...)
	}
	plans[asmGate] = planOf(isolated, "no assembly file, and this tier allows assembly inside C")

	if isGNUTier(tier) {
		plans[gnuInventoryGate] = filePlan("", withIncluded(sliceDir, m, shipped))
	}
	return plans
}

// PlansFor are the plans a stored result of the slice is held against.
func PlansFor(sliceDir string, m *contract.Manifest, sdk bool) map[string]gatePlan {
	plans := layer1Plans(sliceDir, m, sdk, false)
	maps.Copy(plans, lanePlans(sliceDir, m, sdk))
	return plans
}

func filePlan(none string, lists ...[]string) gatePlan {
	return planOf(cleanItems(slices.Concat(lists...)), none)
}

// cleanItems are the names as an account holds them.
func cleanItems(files []string) []string {
	var out []string
	for _, f := range files {
		if f != "" {
			out = append(out, sliceItem("", f))
		}
	}
	return out
}

// cppcheckPlan: a slice with several backends is analyzed once for each, and a
// source that no lane here builds with the lane that a user could build it for.
func cppcheckPlan(sliceDir string, m *contract.Manifest, cSources []string, none string) gatePlan {
	paths := make([]string, 0, len(cSources))
	for _, s := range cSources {
		paths = append(paths, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	runs := cppcheckRuns(sliceDir, m, paths)
	var items []string
	read := map[string]bool{}
	for _, r := range runs {
		for _, path := range r.files {
			name := sliceItem(sliceDir, path)
			read[name] = true
			items = append(items, backendItem(r.label, name))
		}
	}
	for _, name := range cleanItems(cSources) {
		if !read[name] { // no run reads it, so the gate cannot pass
			items = append(items, name)
		}
	}
	return planOf(append(items, cleanItems(cHarnesses(m))...), none)
}

// noLane labels a run with sources that only a user's own lane builds.
const noLane = "of a user's own lane"

// backendRun is one run of a whole-program check: the sources of one backend.
type backendRun struct {
	label string
	files []string
}

// cppcheckRuns returns the runs that together read every one of files, each
// with the sources of one program, since rules 8.6 and 8.7 ask about the
// program: one definition, and a use in another file. Lanes that choose the
// same sources of the slice share a run: a dependency's choice changes nothing
// Cppcheck reads. A slice with one set of sources has one run without a label.
// A source that no lane of this machine builds (CP 9.13h) is read as a user
// builds it, on the first lane whose os_decl facts a profile can turn to its
// source_when.
func cppcheckRuns(sliceDir string, m *contract.Manifest, files []string) []backendRun {
	if len(files) == 0 {
		return nil
	}
	if !m.HasSourceConditions() {
		return []backendRun{{files: files}}
	}
	var runs []backendRun
	built, seen := map[string]bool{}, map[string]bool{}
	add := func(label string, own []string) {
		for _, f := range own {
			built[f] = true
		}
		runs = append(runs, backendRun{label, own})
	}
	for _, l := range lanes.All() {
		if l.Name == lanes.LaneAnalysis {
			continue
		}
		own := sliceSourcePaths(sliceDir, m, l.Name)
		var chosen []string
		for _, f := range own {
			name := sliceItem(sliceDir, f)
			if _, conditional := m.SourceCondition(name); conditional {
				chosen = append(chosen, name)
			}
		}
		if label := strings.Join(chosen, "+"); !seen[label] && len(own) > 0 {
			seen[label] = true
			add(label, own)
		}
	}
	lanesHere := len(runs)
	for _, f := range files {
		if built[f] {
			continue
		}
		label := noLane
		if n := len(runs) - lanesHere; n > 0 {
			label = fmt.Sprintf("%s %d", noLane, n+1)
		}
		add(label, userLaneSources(sliceDir, m, f, files, built))
	}
	if len(runs) == 1 { // the condition holds everywhere
		return []backendRun{{files: runs[0].files}}
	}
	return runs
}

// userLaneSources returns the sources of a program that holds f: those of the
// first lane that builds f once its os_decl facts are f's. The facts of the
// other sources in files that nothing has built yet follow where they agree, so
// that one run reads them all. f stands alone if there is no such lane.
func userLaneSources(sliceDir string, m *contract.Manifest, f string, files []string, built map[string]bool) []string {
	declsOf := func(f string) map[string]string {
		when, _ := m.SourceCondition(sliceItem(sliceDir, f))
		decls := map[string]string{}
		for k, v := range when {
			if strings.HasPrefix(k, lanes.OSDeclFactPrefix) {
				decls[k] = v
			}
		}
		return decls
	}
	for _, l := range lanes.All() {
		if l.Name == lanes.LaneAnalysis {
			continue
		}
		over := declsOf(f)
		own, err := selectionLane(l.Name).WithFacts(over)
		if err != nil || !m.SourceOnLaneFacts(sliceItem(sliceDir, f), own) {
			continue
		}
		for _, other := range files {
			if built[other] {
				continue
			}
			more := maps.Clone(over)
			agree := true
			for k, v := range declsOf(other) {
				agree = agree && (more[k] == "" || more[k] == v)
				more[k] = v
			}
			if next, err := own.WithFacts(more); agree && err == nil && m.SourceOnLaneFacts(sliceItem(sliceDir, other), next) {
				over, own = more, next
			}
		}
		return sourcePathsOn(sliceDir, m, own)
	}
	return []string{f}
}

// backendItem names a file read for one backend; a lane that builds no
// conditional file has no label, and its files keep their plain names.
func backendItem(label, file string) string {
	if label == "" {
		return file
	}
	return "backend " + label + ":" + file
}

// stampPlan: the files whose first line claims that they are not portable, and
// those that cannot be read, since nobody knows what they claim.
func stampPlan(sliceDir string, m *contract.Manifest, compiled []string) gatePlan {
	if m.SchemaVersion < contract.ManifestSchemaV2 {
		return idlePlan("schema_version 1 slice: no Stamp v2 to justify")
	}
	files := slices.Concat([]string{m.Header}, compiled, m.GeneratedHeaders())
	for _, f := range m.SpillFiles() {
		if contract.IsGeneratedHeaderExt(f) {
			files = append(files, f)
		}
	}
	files = slices.DeleteFunc(cleanItems(withIncluded(sliceDir, m, files)), func(f string) bool {
		raw, err := os.ReadFile(filepath.Join(sliceDir, f))
		first, _, _ := strings.Cut(string(raw), "\n")
		st, ok := stamp.ParseLine(first)
		return err == nil && (!ok || st.Schema != 2 || !st.NonPortable)
	})
	plan := planOf(files, "no non-portable stamps: nothing to justify")
	plan.idle = len(plan.items) == 0
	return plan
}

// staticCheckLanes are the lanes a static check of m is compiled on here.
func staticCheckLanes(m *contract.Manifest) []lanes.Lane {
	return staticCheckLanesWith(m, sdkPresent())
}
