package timing_test

// CP 8.21k, Do step 1: every paired-rule timing check and every bench gate,
// with its process model. A layout regime (code and stack placement fixed
// for a process's life, CP 8.21f) hides from an A/A spread whose rounds share
// one process, so each check here either spreads its rounds across fresh
// processes, each warmed up before it is timed, or says why it cannot have a
// layout regime. TestTimingProcessModels fails when a new one appears
// without an entry, so the list stays whole.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The process models.
const (
	// perRound: each round (or each sample) runs in a process of its own,
	// and each process warms up before its timed part.
	perRound = "process per round"
	// commonMode: one process, but both sides run the same code at the
	// same addresses, so a layout regime moves both alike.
	commonMode = "one process, common mode"
	// noCode: times no code (fixed samples, or the clock itself).
	noCode = "times no code"
)

type timingCheck struct {
	File, Func, Model, Why string
}

// timingChecks is the list (Do step 1). The bench harness (t_bench_run,
// include/tartarus_bench.h) runs untimed warm-up samples before its timed
// ones in every process: every bench adapter in the tree asks for 4.
var timingChecks = []timingCheck{
	{"internal/timing/nearasm_test.go", "judge", perRound,
		"the near-assembly experiment (TestNearAsmExperiment, TestNearAsmSmoke): run.sh starts one driver process per round " +
			"and implementation (driver time <case> <round> <slot>), each after a warm-up round it discards, so no " +
			"implementation gains the first-runner edge; each implementation's rounds must show more than one stack " +
			"offset (nearAsmLayoutSpread). CP 8.21f ran all rounds of a case in one process"},
	{"internal/timing/timing_test.go", "TestSlowSyntheticCoreFails", commonMode,
		"both sides call the same function (work) from the same goroutine on the same pinned thread, after a warm-up " +
			"call; only the iteration count differs, so a regime of this process's layout slows both sides alike"},
	{"internal/timing/timing_test.go", "TestPairedVerdict", noCode,
		"fixed samples pin Judge and JudgeWithRetry"},
	{"internal/gates/bench.go", "RunBench", perRound,
		"a slice's bench run: one bench process (executeBench) per program, its harness warming up first; every check " +
			"that compares bench numbers runs it once per round, each in its own sandbox"},
	{"internal/gates/bench.go", "runOnBenchCPU", perRound,
		"starts every timed bench program, one process per call, after keeping the bench CPU busy until its clock is up (CP 8.24, 8.33a)"},
	{"internal/gates/bench.go", "wakeBurst", noCode,
		"runs an empty loop on the bench CPU before a timed program and reads that CPU's clock; the loop is not timed (CP 8.33a)"},
	{"internal/gates/bench.go", "calibrateBenchTicks", noCode,
		"reads the TSC against wall time to turn ticks into seconds; no routine is timed, so no code layout enters it"},
	{"internal/e2e/objconst_test.go", "TestObjConstZeroCostE2E", perRound,
		"each round is its own tartarus bench run (a sandbox and a bench process), whose harness warms up first"},
	{"internal/export/inline_test.go", "TestInlineParity", perRound,
		"each round is its own sandbox bench run (benchMedianInSandbox), whose harness warms up first"},
	{"internal/export/restrict_test.go", "TestRestrictParity", perRound,
		"one sandbox, one bench process per round and side (timed.sh), each started once the clock of its CPU is up and timing after an untimed warm-up block"},
	{"internal/gates/siteassert_test.go", "checkSiteAssertCore", perRound,
		"each round is its own sandbox bench run (siteAssertBenchMedian), whose harness warms up first"},
	{"internal/gates/bench_test.go", "TestBenchRepeatStability", perRound,
		"three sandbox bench runs, each its own process; the bench harness warms up first"},
	{"internal/gates/bench_test.go", "TestBenchRatioStability", perRound,
		"three sandbox bench runs; each run's oracle comparison is compareBenchSources"},
	{"internal/gates/bench_test.go", "TestBenchWakesCPU", noCode,
		"a stand-in taskset prints a fixed bench line; the test checks what is started and in which order"},
	{"internal/gates/bench.go", "measureBenchAA", perRound,
		"L4-bench's A/A band: 20 pairs, each run its own bench process (executeBench), the harness warming up first"},
	{"internal/gates/bench.go", "compareBench", perRound,
		"L4-bench oracle, command form: every sample its own process (executeBench), the harness warming up first"},
	{"internal/gates/bench.go", "compareBenchSources", perRound,
		"L4-bench oracle, source form: one bench-driver process per round, which runs a warm-up pair it discards " +
			"before the timed pair. Before CP 8.21k one process ran all three rounds"},
}

// timingMarkers find a paired-rule timing check or a bench gate in a
// function body: the paired rule (timing.Judge, a hand-written
// "1.0-noise" window), a bench run on the bench CPU. A tripwire for the
// usual shapes, not a proof: a check written another way must still be
// added to the list by hand.
var timingMarkers = regexp.MustCompile(`\btiming\.(Judge|JudgeWithRetry)\(|\bJudgeWithRetry\(|\bJudge\(|\b1(\.0)?\s*-\s*noise\b|\b(executeBench|runOnBenchCPU)\(|"taskset",\s*"-c"`)

// TestTimingProcessModels checks the list against the tree: every entry
// names a function that exists, with a known model and a reason, and every
// function carrying a timing marker is listed (outside internal/timing's
// rule itself and the bench primitive executeBench).
func TestTimingProcessModels(t *testing.T) {
	root := nearAsmRoot(t)
	listed := map[string]timingCheck{}
	for _, c := range timingChecks {
		if c.Model != perRound && c.Model != commonMode && c.Model != noCode {
			t.Errorf("%s %s: unknown process model %q", c.File, c.Func, c.Model)
		}
		if strings.TrimSpace(c.Why) == "" {
			t.Errorf("%s %s: no reason given for its process model", c.File, c.Func)
		}
		listed[c.File+" "+c.Func] = c
	}
	found := map[string]bool{}
	marked := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "node_modules", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || rel == "internal/timing/timing.go" || rel == "internal/timing/processmodel_test.go" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := rel + " " + fn.Name.Name
			if _, ok := listed[key]; ok {
				found[key] = true
			}
			body := src[fset.Position(fn.Body.Pos()).Offset:fset.Position(fn.Body.End()).Offset]
			if fn.Name.Name != "executeBench" && timingMarkers.Match(body) {
				marked[key] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range timingChecks {
		if !found[c.File+" "+c.Func] {
			t.Errorf("listed timing check %s %s: no such function", c.File, c.Func)
		}
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for k := range marked {
			if !yield(k) {
				return
			}
		}
	}) {
		if _, ok := listed[key]; !ok {
			t.Errorf("%s times code (paired rule or bench run) but is not in timingChecks: give it a process model (CP 8.21k)", key)
		}
	}
	t.Logf("%d timing checks listed, %d found by marker", len(timingChecks), len(marked))
}
