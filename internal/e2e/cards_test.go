package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// passingFixture is a fixture a finished card shipped as its passing example.
type passingFixture struct {
	dir   string
	cards string // the cards whose Done-when line it proves
	claim string // the report's claim, "" when the report carries none
	// skips maps a gate to a part of the reason it must be skipped with.
	skips map[string]string
	// says maps a gate that must pass to a part of its summary.
	says map[string]string
	// gnu lists the GNU extension kinds, each used once.
	gnu []string
	// warns are the rule ids of the findings a pass may carry.
	warns []string
	// proofs is what L5-cbmc says of the exported functions (CP 9.13l): their
	// number, those proved for every input, for the tests' values, not at all.
	proofs *[4]int
	// duties are what the callers have to keep, as "function: condition".
	duties []string
}

const (
	noDOS  = "accepts C89 only"
	noLP64 = "non-portable 64-bit"
)

// passingFixtures is every slice of testdata/ that must pass a full verify.
// CP 9.13c: until then most ran only in the Verify block of the card that
// added them, and four C++ fixtures and gen_container had stopped passing.
var passingFixtures = []passingFixture{
	{dir: "atomic_hosted", cards: "9.9"},
	{dir: "atomics_ok", cards: "9.9"},
	{dir: "bench_ok", cards: "5.2"},
	{dir: "bidi_ok", cards: "9.15"},
	{dir: "c11_atomics", cards: "9.9"},
	{dir: "c11_atomics_unlocked_ok", cards: "9.13l", proofs: &[4]int{3, 0, 3, 0}, duties: []string{"c11free_run: v <= 1U"}},
	{dir: "c11_threads", cards: "9.13", proofs: &[4]int{4, 0, 2, 2}, duties: []string{"c11_threads_init: input <= 1000U"}},
	{dir: "cbmc_cxx_ok", cards: "4.6c", claim: "none", says: map[string]string{"L5-cbmc": "VERIFICATION SUCCESSFUL (--cpp11"}},
	{dir: "concurrency_ok", cards: "9.1"},
	{dir: "ctx_clobber", cards: "9.14"},
	{dir: "ctx_hosted", cards: "9.14"},
	{dir: "dialect_c11", cards: "4.2 4.3", says: map[string]string{"L1-gcc": "std=c11", "L1-clang": "std=c11", "L5-cbmc": "--c11"}, skips: map[string]string{"L2-dos": noDOS}},
	{dir: "dialect_c17", cards: "4.2 4.3", says: map[string]string{"L1-gcc": "std=c17", "L1-clang": "std=c17"}, skips: map[string]string{"L2-dos": noDOS}},
	{dir: "dialect_c23", cards: "4.4", claim: "none", skips: map[string]string{"L1-cppcheck-misra": "makes no claim for C23", "L2-dos": noDOS}},
	{dir: "dialect_c99", cards: "4.2 4.3", says: map[string]string{"L1-gcc": "std=c99", "L1-clang": "std=c99", "L5-cbmc": "--c99"}, skips: map[string]string{"L2-dos": noDOS}},
	{dir: "dialect_cxx17", cards: "4.6b 4.6c", claim: "none",
		says:  map[string]string{"L1-gcc": "g++ std=c++17", "L1-clang": "clang++-20 std=c++17", "L1-clang-tidy": "std=c++17", "L1-tartarus-lint": "std=c++17", "L5-cbmc": "--cpp11"},
		skips: map[string]string{"L1-cppcheck-misra": "makes no claim for C++", "L2-dos": noDOS, "L3-sparc-leon3": "strict C89", "L4-musl": "no C++ driver"}},
	{dir: "dialect_gnu11", cards: "4.5", claim: "none (uses GNU extensions: __attribute__, typeof)", gnu: []string{"__attribute__", "typeof"},
		warns: []string{"T-L1-GNU-INVENTORY"}, says: map[string]string{"L1-gcc": "std=gnu11", "L4-gcc-analyzer": "-fanalyzer"}},
	{dir: "dialect_gnuxx17", cards: "4.6b", claim: "none", says: map[string]string{"L1-gcc": "g++ std=gnu++17"}},
	{dir: "floor_c11", cards: "4.3"},
	{dir: "floor_c17", cards: "4.3"},
	{dir: "floor_c99", cards: "4.3"},
	{dir: "gen_container", cards: "4.15"},
	{dir: "div_ok", cards: "9.19"},
	{dir: "index_ok", cards: "9.13l", proofs: &[4]int{6, 5, 1, 0}, duties: []string{"pick_known: i < (t_u32)PICK_COUNT"}},
	{dir: "kernel_ok", cards: "4.6", claim: "none (uses GNU extensions: __attribute__, typeof)", gnu: []string{"__attribute__", "typeof"},
		warns: []string{"T-L1-GNU-INVENTORY"}, skips: map[string]string{"L4-musl": "kernel profile", "L4-msan": "kernel profile"}},
	{dir: "lockorder_ok", cards: "9.2"},
	{dir: "migrate_cxx_extract", cards: "4.12", claim: "none"},
	{dir: "padding_ok", cards: "9.17"},
	{dir: "reentrant_ok", cards: "9.18"},
	{dir: "stack_ok_freestanding", cards: "8.12"},
	{dir: "stack_ok_hosted", cards: "8.12"},
	{dir: "static_checks_ok", cards: "5.9"},
	{dir: "tier1_lp64_ok", cards: "4.1", skips: map[string]string{"L2-dos": noLP64, "L3-sparc-leon3": noLP64, "L4-win-llp64": noLP64}},
	{dir: "u64_repr_ok", cards: "6.6"},
}

// otherFixtures names the E2E test that runs each remaining slice of testdata/.
// The ones only unit tests read are in the "none" rule of affected.json.
var otherFixtures = map[string]string{
	"adopted_fuzz":       "TestAdoptedFixturesE2E",
	"adopted_kv":         "TestAdoptedFixturesE2E",
	"adopted_mixed":      "TestAdoptedFixturesE2E",
	"adopted_newleak":    "TestAdoptedFixturesE2E",
	"asm_frame":          "TestAsmFramesOnTheMachine",
	"asm_ok":             "TestAsmFixtures",
	"dos16_float":        "TestDOS16FloatFixture",
	"dos_32bit_fallback": "TestDOS32BitFallbackAndSetupMSVCGuardE2E",
	"f64_bits_ok":        "TestF64BitsDiffExecE2E",
	"generated_bison":    "TestGeneratedFindingE2E",
	"migrate_c99":        "TestMigrateE2E",
	"negprobe_ok":        "TestNegProbeOKE2E",
	"os_bare_ok":         "TestOsFixturesE2E",
	"os_hosted_ok":       "TestOsFixturesE2E",
	"recursion_adopted":  "TestTranscripts",
	"test_programs_ok":   "TestTestProgramsE2E",
	"threads_ok":         "TestThreadCreationE2E",
	"threads_quarantine": "TestThreadCreationE2E",
}

// TestEveryFixtureHasARun (CP 9.13c): every slice directly under testdata/ is
// in passingFixtures, or names an existing E2E test that reads it, or is named
// by a unit test, so a fixture that only a finished card's Verify block ever
// ran is refused.
func TestEveryFixtureHasARun(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(root, "testdata", "*", contract.ManifestFilename))
	if err != nil || len(found) < 40 {
		t.Fatalf("found %d fixtures (%v)", len(found), err)
	}
	var e2e, unit strings.Builder
	files, _ := filepath.Glob(filepath.Join(root, "internal", "*", "*_test.go"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(filepath.Dir(f)) == "e2e" {
			e2e.Write(raw)
		} else {
			unit.Write(raw)
		}
	}
	seen := map[string]bool{}
	for _, f := range found {
		seen[filepath.Base(filepath.Dir(f))] = true
	}
	for _, problem := range fixtureProblems(seen, passingFixtures, otherFixtures, e2e.String(), unit.String()) {
		t.Error(problem)
	}
	// The failing examples: a fixture nobody lists, a test that is gone, a
	// row whose fixture is gone, and one listed twice.
	got := fixtureProblems(map[string]bool{"new": true, "gone_test": true, "both": true, "unit": true}, []passingFixture{{dir: "both"}, {dir: "stale"}},
		map[string]string{"gone_test": "TestNoSuchName", "both": "TestX"}, "func TestX(", `filepath.Join("testdata", "unit")`)
	if len(got) != 4 {
		t.Errorf("want 4 problems in the failing example, got %q", got)
	}
}

func fixtureProblems(found map[string]bool, passing []passingFixture, other map[string]string, e2e, unit string) []string {
	var out []string
	listed := map[string]bool{}
	for _, f := range passing {
		listed[f.dir] = true
		if !found[f.dir] {
			out = append(out, "passingFixtures names testdata/"+f.dir+", which does not exist")
		}
		if _, dup := other[f.dir]; dup {
			out = append(out, "testdata/"+f.dir+" is in both tables")
		}
	}
	for dir, test := range other {
		listed[dir] = true
		if !found[dir] {
			out = append(out, "otherFixtures names testdata/"+dir+", which does not exist")
		}
		if !regexp.MustCompile(`(?m)^func ` + test + `\(`).MatchString(e2e) {
			out = append(out, "testdata/"+dir+": no test "+test)
		}
	}
	for dir := range found {
		if !listed[dir] && !strings.Contains(unit, `"`+dir+`"`) {
			out = append(out, "testdata/"+dir+" is a slice no test runs: add it to passingFixtures, to otherFixtures with the E2E test that reads it, or read it in a unit test")
		}
	}
	slices.Sort(out)
	return out
}

// TestPassingFixturesE2E (CP 9.13c) runs a full verify on every fixture of
// passingFixtures at its committed lock and requires what its card promised.
func TestPassingFixturesE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	run := func(base string, f passingFixture) {
		t.Run(f.dir, func(t *testing.T) {
			t.Parallel()
			mirror := t.TempDir()
			src := filepath.Join(root, base, f.dir)
			dir := filepath.Join(mirror, base, f.dir)
			copyLockedSlice(t, src, dir)
			mirrorFixtureDeps(t, root, mirror, src, map[string]bool{})
			code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
			for _, p := range f.problems(code, rep) {
				t.Errorf("CP %s: %s", f.cards, p)
			}
			if t.Failed() {
				t.Log(raw)
			}
		})
	}
	for _, f := range passingFixtures {
		run("testdata", f)
	}
	for _, f := range passingExamples {
		run("examples", f)
	}
}

// passingExamples are the locked examples as they ship; TestPositiveExamplesE2E
// locks copies of the others anew. No example has a finding (CP 8.7, 8.9,
// 8.13, 8.29).
var passingExamples = []passingFixture{
	{dir: "concurrent_counter", cards: "8.13"},
	{dir: "cxx_ringbuf", cards: "4.6d", claim: "none", skips: map[string]string{
		"L1-cppcheck-misra": "MISRA C:2025 makes no claim for C++", "L1-c23-forward": "skipped for cxx17_strict", "L2-dos": noDOS,
		"L3-kernel": "strict C89", "L3-sparc-leon3": "strict C89", "L3-sparc-user": "strict C89", "L3-sparc64-user": "strict C89", "L4-musl": "no C++ driver",
	}},
	{dir: "host_cat", cards: "8.13"},
	{dir: "ringbuf", cards: "8.13"},
}

func (f passingFixture) problems(code int, rep diag.Report) []string {
	var out []string
	if code != 0 || rep.Status != diag.StatusPass {
		out = append(out, "verify failed")
	}
	if rep.Claim != f.claim {
		out = append(out, "claim is "+rep.Claim+", want "+f.claim)
	}
	// CP 4.6d: a C++ slice says why it makes no claim.
	if c := rep.ComplianceReport; c != nil && strings.Contains(c.Tier, "xx") && c.Claim != "none (MISRA C:2025 does not cover C++)" {
		out = append(out, "the C++ claim is "+c.Claim)
	}
	for _, d := range rep.Diagnostics {
		if !slices.Contains(f.warns, d.RuleID) {
			out = append(out, "unexpected finding "+d.RuleID)
		}
	}
	// CP 4.3: the floor's size and one enforcement state per guideline.
	if rep.Coverage == nil || len(rep.Coverage.Guidelines) != rep.Coverage.FloorSize || (rep.Coverage.FloorSize == 0) != strings.HasPrefix(f.claim+"/", "none/") {
		out = append(out, "the MISRA floor is missing or incomplete")
	} else {
		for _, g := range rep.Coverage.Guidelines {
			if g.Status == "" {
				out = append(out, string(g.ID)+" has no enforcement state")
			}
		}
	}
	gate := func(name string) diag.GateResult {
		for _, g := range rep.Gates {
			if g.Name == name {
				return g
			}
		}
		return diag.GateResult{}
	}
	// Every tier runs or skips by name at least these many gates.
	if len(rep.Gates) < fixtureGates {
		out = append(out, "only "+strconv.Itoa(len(rep.Gates))+" gates in the report")
	}
	for name, why := range f.skips {
		if g := gate(name); g.Status != diag.StatusSkipped || !strings.Contains(g.Summary, why) {
			out = append(out, name+" is not skipped for "+why)
		}
	}
	for name, say := range f.says {
		if g := gate(name); g.Status != diag.StatusPass || !strings.Contains(g.Summary, say) {
			out = append(out, name+" does not pass saying "+say)
		}
	}
	out = append(out, f.proofProblems(gate("L5-cbmc"))...)
	// CP 3.3: a gate that ran clang names its version.
	if g := gate("L1-clang"); len(g.Provenance) != 1 || !strings.Contains(g.Provenance[0].ToolchainVersion, "clang version ") {
		out = append(out, "L1-clang names no clang version")
	}
	if len(rep.GNUInventory) != len(f.gnu) {
		out = append(out, "the GNU inventory has the wrong length")
	} else {
		for i, e := range rep.GNUInventory {
			if e.Kind != f.gnu[i] || e.Count != 1 || len(e.Locations) != 1 {
				out = append(out, "the GNU inventory is wrong at "+e.Kind)
			}
		}
	}
	return out
}

// proofProblems (CP 9.13l): every slice whose proofs ran counts each exported
// function once, and names those that are not proved for every input.
func (f passingFixture) proofProblems(g diag.GateResult) []string {
	if g.Status != diag.StatusPass {
		if f.proofs == nil {
			return nil
		}
		return []string{"L5-cbmc did not run"}
	}
	n := g.Functions
	if n == nil {
		return []string{"L5-cbmc does not count the exported functions"}
	}
	var out []string
	if n.Exported == 0 || n.Exported != n.EveryInput+n.TestValues+n.NotAtAll || len(n.Gaps) != n.TestValues+n.NotAtAll {
		out = append(out, fmt.Sprintf("the numbers of functions do not add up: %+v", *n))
	}
	if got := [4]int{n.Exported, n.EveryInput, n.TestValues, n.NotAtAll}; f.proofs != nil && got != *f.proofs {
		out = append(out, fmt.Sprintf("functions: %v, want %v", got, *f.proofs))
	}
	var duties []string
	for _, d := range n.Duties {
		duties = append(duties, d.Function+": "+d.Condition)
	}
	if f.proofs != nil && !slices.Equal(duties, f.duties) {
		out = append(out, fmt.Sprintf("duties: %q, want %q", duties, f.duties))
	}
	return out
}

// fixtureGates is the shortest list of a full check: a plain C slice's.
const fixtureGates = 29

// TestPassingFixtureProblems: the table's own check refuses a report that
// fails, claims, warns, runs a gate it must skip or omits what it must say.
func TestPassingFixtureProblems(t *testing.T) {
	f := passingFixture{dir: "x", claim: "none", proofs: &[4]int{3, 1, 1, 1}, duties: []string{"a: n < 4U"}, skips: map[string]string{"L2-dos": "why"}, says: map[string]string{"L1-gcc": "std=c17"}, gnu: []string{"typeof"}}
	rest := make([]diag.GateResult, fixtureGates-4)
	good := func() diag.Report {
		rep := diag.Report{Status: diag.StatusPass, Claim: "none", Coverage: &diag.FloorCoverage{},
			GNUInventory: []diag.GNUInventoryEntry{{Kind: "typeof", Count: 1, Locations: []string{"a.c:1"}}},
			Gates: []diag.GateResult{{Name: "L2-dos", Status: diag.StatusSkipped, Summary: "why"}, {Name: "L1-gcc", Status: diag.StatusPass, Summary: "std=c17"},
				{Name: "L1-clang", Status: diag.StatusPass, Provenance: []diag.Provenance{{ToolchainVersion: "Debian clang version 20"}}}}}
		rep.Gates = append(rep.Gates, diag.GateResult{Name: "L5-cbmc", Status: diag.StatusPass, Functions: &diag.FunctionProofs{Exported: 3, EveryInput: 1, TestValues: 1, NotAtAll: 1,
			Gaps: []diag.FunctionGap{{Function: "b"}, {Function: "c"}}, Duties: []diag.CallerDuty{{Function: "a", Condition: "n < 4U"}}}})
		rep.Gates = append(rep.Gates, rest...)
		return rep
	}
	if got := f.problems(0, good()); len(got) != 0 {
		t.Fatalf("a good report has problems: %q", got)
	}
	if f.problems(1, good()) == nil {
		t.Error("a non-zero exit passes")
	}
	for name, breakIt := range map[string]func(*diag.Report){
		"status": func(r *diag.Report) { r.Status = diag.StatusFail }, "claim": func(r *diag.Report) { r.Claim = "" },
		"no gates": func(r *diag.Report) { r.Gates = r.Gates[:3] },
		"finding":  func(r *diag.Report) { r.Diagnostics = []diag.Diagnostic{{RuleID: "T-X"}} }, "no floor": func(r *diag.Report) { r.Coverage = nil },
		"floor on a none claim": func(r *diag.Report) {
			r.Coverage = &diag.FloorCoverage{FloorSize: 1, Guidelines: []diag.FloorGuideline{{ID: "a", Status: "b"}}}
		},
		"skip ran": func(r *diag.Report) { r.Gates[0].Status = diag.StatusPass }, "skip reason": func(r *diag.Report) { r.Gates[0].Summary = "" },
		"summary": func(r *diag.Report) { r.Gates[1].Summary = "" }, "version": func(r *diag.Report) { r.Gates[2].Provenance[0].ToolchainVersion = "" },
		"no functions": func(r *diag.Report) { r.Gates[3].Functions = nil }, "a function lost": func(r *diag.Report) { r.Gates[3].Functions.Exported = 4 },
		"a gap lost": func(r *diag.Report) { r.Gates[3].Functions.Gaps = nil }, "a duty lost": func(r *diag.Report) { r.Gates[3].Functions.Duties = nil },
		"other numbers": func(r *diag.Report) { r.Gates[3].Functions.EveryInput, r.Gates[3].Functions.TestValues = 0, 2 }, "no proof": func(r *diag.Report) { r.Gates[3].Status = diag.StatusSkipped },
		"count": func(r *diag.Report) { r.GNUInventory[0].Count = 0 }, "inventory": func(r *diag.Report) { r.GNUInventory = nil },
	} {
		r := good()
		breakIt(&r)
		if len(f.problems(0, r)) == 0 {
			t.Errorf("%s: a broken report passes", name)
		}
	}
}

// adoptReport is the part of `tartarus adopt --json` the adopted fixtures pin.
type adoptReport struct {
	Status     string `json:"status"`
	Claim      string `json:"claim"`
	OracleExit *int   `json:"oracle_exit"`
	LeakCount  *int   `json:"leak_count"`
	Units      []struct {
		Name        string            `json:"name"`
		Kind        string            `json:"kind"`
		Tier        string            `json:"tier"`
		Claim       string            `json:"claim"`
		ClaimReason string            `json:"claim_reason"`
		Reason      string            `json:"reason"`
		Sources     []string          `json:"sources"`
		Gates       []diag.GateResult `json:"gates"`
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	} `json:"units"`
	Fuzz struct {
		Enabled bool `json:"enabled"`
		Runs    int  `json:"runs"`
		Crashes *int `json:"crashes"`
		Diff    *struct {
			Delta     *int `json:"delta_crashes"`
			Regressed bool `json:"regressed"`
		} `json:"baseline_diff"`
	} `json:"fuzz"`
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
}

// TestAdoptedFixturesE2E (CP 4.9, CP 4.10; standing since CP 9.13c) adopts the
// four adopted fixtures: a clean C project, a mixed C and C++ one whose C++17
// file becomes a sibling slice with no MISRA claim and whose older file is a
// passenger with no tier, one that gained a leak, and one with a fuzz harness.
func TestAdoptedFixturesE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	adopt := func(t *testing.T, name string, args ...string) (int, adoptReport, string) {
		dir := filepath.Join(t.TempDir(), name)
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(root, "testdata", name))); err != nil {
			t.Fatal(err)
		}
		// Stdout alone: a check that has to wait for a sandbox says so on stderr.
		raw, code := runTartarusOut(t, bin, append([]string{"adopt", dir, "--image", image, "--json"}, args...)...)
		var rep adoptReport
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatalf("adopt %s: %v\n%s", name, err, raw)
		}
		return code, rep, string(raw)
	}
	is := func(p *int, want int) bool { return p != nil && *p == want }
	t.Run("adopted_kv", func(t *testing.T) {
		t.Parallel()
		code, rep, raw := adopt(t, "adopted_kv")
		if code != 0 || rep.Status != diag.StatusPass || !is(rep.OracleExit, 0) || !is(rep.LeakCount, 0) || rep.Fuzz.Enabled {
			t.Fatalf("want a green adoption with oracle exit 0, no leak and no fuzzing:\n%s", raw)
		}
	})
	t.Run("adopted_mixed", func(t *testing.T) {
		t.Parallel()
		code, rep, raw := adopt(t, "adopted_mixed")
		if code != 0 || rep.Status != diag.StatusPass || len(rep.Units) != 3 {
			t.Fatalf("want a green adoption of three units:\n%s", raw)
		}
		slice, passenger := rep.Units[1], rep.Units[2]
		if slice.Kind != "slice" || slice.Tier != contract.ComplianceCxx17Strict || slice.Claim != "none" || slice.ClaimReason == "" ||
			!slices.Equal(slice.Sources, []string{"modern.cpp"}) || len(slice.Diagnostics) == 0 ||
			!slices.ContainsFunc(slice.Gates, func(g diag.GateResult) bool { return g.Name == "L4-gcc-O2" && g.Status == diag.StatusPass }) {
			t.Errorf("the C++17 file is no exercised cxx17_strict sibling with findings and no claim: %+v", slice)
		}
		if passenger.Kind != "passenger" || passenger.Tier != "" || !slices.Equal(passenger.Sources, []string{"legacy98.cpp"}) ||
			!strings.Contains(passenger.Reason, "does not compile as C++17") {
			t.Errorf("the C++98 file is no passenger with its reason: %+v", passenger)
		}
	})
	t.Run("adopted_newleak", func(t *testing.T) {
		t.Parallel()
		code, rep, raw := adopt(t, "adopted_newleak")
		if code == 0 || rep.Status != diag.StatusFail || !is(rep.LeakCount, 1) || !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
			return d.RuleID == "T-ADOPT-RATCHET-REGRESSION" && strings.Contains(d.Message, "leak_count: 0 -> 1")
		}) {
			t.Fatalf("want the leak regression with its counts:\n%s", raw)
		}
	})
	t.Run("adopted_fuzz", func(t *testing.T) {
		t.Parallel()
		code, rep, raw := adopt(t, "adopted_fuzz", "--fuzz", "harness/fuzz_parse.c")
		if code != 0 || rep.Status != diag.StatusPass || !rep.Fuzz.Enabled || rep.Fuzz.Runs == 0 || !is(rep.Fuzz.Crashes, 0) ||
			rep.Fuzz.Diff == nil || !is(rep.Fuzz.Diff.Delta, 0) || rep.Fuzz.Diff.Regressed {
			t.Fatalf("want clean fuzz runs against the baseline:\n%s", raw)
		}
	})
}

// TestMigrateE2E (CP 4.12; standing since CP 9.13c): testdata/migrate_c99
// becomes a portable slice that verifies, with the tier recorded; the tier can
// then not be weakened.
func TestMigrateE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := t.TempDir()
	copyLockedSlice(t, filepath.Join(root, "testdata", "migrate_c99"), dir)
	code, raw := runTartarus(t, bin, "migrate", "--to", contract.CompliancePortable, dir, "--image", image, "--json")
	var rep struct {
		Status   string  `json:"status"`
		Promoted bool    `json:"promoted"`
		Ratio    float64 `json:"portable_ratio"`
	}
	if err := json.Unmarshal([]byte(raw), &rep); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	tr, err := contract.LoadTierRatchet(dir)
	if code != 0 || rep.Status != diag.StatusPass || !rep.Promoted || rep.Ratio != 1 || err != nil || tr == nil || tr.BestTier != contract.CompliancePortable {
		t.Fatalf("migrate: exit %d, ratchet %+v (%v)\n%s", code, tr, err, raw)
	}
	code, check, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || check.Status != diag.StatusPass || len(check.Diagnostics) != 0 {
		t.Fatalf("the migrated slice does not verify:\n%s", raw)
	}
	path := filepath.Join(dir, contract.ManifestFilename)
	m, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	weaker := strings.Replace(string(m), `"portable"`, `"c99_strict", "compliance_reason": "the tier this fixture came from"`, 1)
	if weaker == string(m) {
		t.Fatalf("the migrated manifest does not say portable:\n%s", m)
	}
	if err := os.WriteFile(path, []byte(weaker), 0o644); err != nil {
		t.Fatal(err)
	}
	code, check, raw = runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("a weaker tier passes:\n%s", raw)
	}
	assertFinding(t, check, planted{"L0-manifest", contract.TierRegressionRuleID, "", 0, `slice "mc99" recorded best tier "portable" .* declares tier "c99_strict"`})
}

// TestGeneratedFindingE2E (CP 4.7; standing since CP 9.13c): a finding in a
// generated file is reported there and names the grammar to fix.
func TestGeneratedFindingE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := t.TempDir()
	copyLockedSlice(t, filepath.Join(root, "testdata", "generated_bison"), dir)
	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--fast", "--image", image, "--json")
	if code == 0 || !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
		return d.File == "parser.c" && d.Line > 0 && strings.Contains(d.Hint, "from parser.y") && strings.Contains(d.Hint, "no per-file exemption")
	}) {
		t.Fatalf("want a finding in parser.c that names parser.y:\n%s", raw)
	}
}

// TestCardCommandsE2E (CP 9.13c): what finished cards promised of a command
// that needs the sandbox. Only their own Verify blocks looked before.
func TestCardCommandsE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	budget := filepath.Join(t.TempDir(), "budget.json")
	if err := os.WriteFile(budget, []byte(`{"cap_bytes":1,"release_bytes":1,"additions":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gates := func(m map[string]any) map[string]string {
		out := map[string]string{}
		list, _ := m["gates"].([]any)
		for _, g := range list {
			row, _ := g.(map[string]any)
			name, _ := row["name"].(string)
			out[name], _ = row["status"].(string)
		}
		return out
	}
	for _, tc := range []struct {
		name, card string
		slice      string // copied into the work directory, "" for none
		args       []string
		exit       int
		want       func(map[string]any) bool
	}{
		{"image_over_budget", "0.5", "", []string{"doctor", "--image-report", "--budget-file", budget}, 1, func(m map[string]any) bool {
			ds, _ := m["diagnostics"].([]any)
			d, _ := append(ds, map[string]any{})[0].(map[string]any)
			return m["status"] == "fail" && d["rule_id"] == "T-IMAGE-OVER-BUDGET"
		}},
		{"image_within_budget", "0.5 4.7", "", []string{"doctor", "--image-report"}, 0, func(m map[string]any) bool { return m["status"] == "pass" }},
		{"doctor_probes", "2.6 4.5 7.19", "", []string{"doctor"}, 0, func(m map[string]any) bool {
			g := gates(m)
			return g["doc-misra-texts"] == "pass" && g["doc-gcc-analyzer"] == "pass" && g["doc-spill"] == "pass"
		}},
		{"gcs_deviation_fails", "2.13", "testdata/negative/77_deviation_dir", []string{"audit", "--gcs", "{}"}, 1, func(m map[string]any) bool {
			why, _ := m["deviation"].(string)
			return strings.Contains(why, "deviations/ directory")
		}},
		{"gcs_clean", "2.13", "core/t_u64", []string{"audit", "--gcs", "{}"}, 0, func(m map[string]any) bool { return gcsCounts(m)["compliant"] > 0 }},
		{"gcs_strict_fails", "2.13", "core/t_u64", []string{"audit", "--gcs", "--strict", "{}"}, 1, func(m map[string]any) bool { return gcsCounts(m)["unenforced"] > 0 }},
		{"gcs_atomic", "9.5", "core/t_atomic", []string{"audit", "--gcs", "{}"}, 0, func(m map[string]any) bool {
			got := map[string]string{}
			list, _ := m["rows"].([]any)
			for _, r := range list {
				row, _ := r.(map[string]any)
				id, _ := row["id"].(string)
				raw, _ := json.Marshal(row["evidence_kind"])
				status, _ := row["status"].(string)
				got[id] = status + " " + string(raw)
			}
			return got["Dir 4.3"] == `compliant ["static-decidable","review"]` && got["Dir 4.2"] == `compliant ["review"]`
		}},
		{"audit_limitations", "9.6", "", []string{"audit"}, 0, func(m map[string]any) bool {
			list, _ := m["limitations"].([]any)
			return slices.Contains(list, any("weak-memory: not model checked in v0.4.0; ordering enforced statically"))
		}},
		{"lane_profile_t_os", "7.13", "core/t_os", []string{"check", "{}", "--phase", "verify", "--lane-profile", filepath.Join(root, "testdata", "lane_nodecl_write")}, 0, func(m map[string]any) bool {
			return gates(m)["L4-diff-exec"] == "pass" && gates(m)["L5-cbmc"] == "pass" && m["lane_profile"] != nil
		}},
		{"bench_figures", "5.2", "examples/ringbuf", []string{"bench", "{}"}, 0, func(m map[string]any) bool {
			list, _ := m["benches"].([]any)
			b, _ := append(list, map[string]any{})[0].(map[string]any)
			median, _ := b["median"].(float64)
			p95, _ := b["p95"].(float64)
			perByte, _ := b["cycles_per_byte"].(float64)
			bytes, _ := b["bytes"].(float64)
			return median > 0 && p95 >= median && bytes > 0 && perByte > 0.99*median/bytes && perByte < 1.01*median/bytes
		}},
		{"u64_single_op", "6.5", "core/t_u64", []string{"check", "{}", "--phase", "verify", "--only", "L4-asm-check"}, 0, func(m map[string]any) bool {
			list, _ := m["gates"].([]any)
			g, _ := append(list, map[string]any{})[0].(map[string]any)
			ops, _ := g["asm_ops"].(map[string]any)
			native, _ := ops["x86_64-gcc"].(map[string]any)
			return native["t_u64_add"] == 1.0 && native["t_u64_mul_32x32"] == 1.0
		}},
		{"fixed_on_both_dos", "6.12a", "core/t_fixed", []string{"check", "{}", "--phase", "verify", "--only", "L2-dos"}, 0, func(m map[string]any) bool {
			list, _ := m["gates"].([]any)
			g, _ := append(list, map[string]any{})[0].(map[string]any)
			summary, _ := g["summary"].(string)
			return g["name"] == "L2-dos" && strings.HasPrefix(summary, "16-bit real mode + 32-bit DOS/32A")
		}},
		{"bench_harness_lints", "5.2", "examples/ringbuf", []string{"bench", "{}", "--lint-only"}, 0, func(m map[string]any) bool {
			ds, _ := m["diagnostics"].([]any)
			return m["status"] == "pass" && gates(m)["L1-tartarus-lint"] == "pass" && len(ds) == 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args := slices.Clone(tc.args)
			if tc.slice != "" {
				mirror := t.TempDir()
				src := filepath.Join(root, filepath.FromSlash(tc.slice))
				dir := filepath.Join(mirror, filepath.FromSlash(tc.slice))
				if _, err := os.Stat(filepath.Join(src, contract.LockFilename)); err == nil {
					copyLockedSlice(t, src, dir)
					mirrorFixtureDeps(t, root, mirror, src, map[string]bool{})
				} else {
					copyDir(t, src, dir) // a fixture whose manifest does not load
				}
				args[slices.Index(args, "{}")] = dir
			}
			if args[0] != "audit" {
				args = append(args, "--image", image)
			}
			env, release := os.Environ(), func() {}
			if slices.Contains(args, "--lane-profile") {
				// A test build reuses no stored proof, and the proofs of t_os alone
				// take most of the time that a check has (CP 9.13m).
				env, release = acquireTwoSlots(t)
			}
			out, code := runTartarusEnv(t, env, bin, append(args, "--json")...)
			release()
			var m map[string]any
			if err := json.Unmarshal(out, &m); err != nil || code != tc.exit || m["report_schema"] != float64(diag.ReportSchemaVersion) || !tc.want(m) {
				t.Errorf("CP %s: %v: exit %d (want %d), %v:\n%.1500s", tc.card, args, code, tc.exit, err, out)
			}
		})
	}
}

// gcsCounts returns the summary of an audit --gcs document that has no
// deviation and one state per guideline.
func gcsCounts(m map[string]any) map[string]float64 {
	out, total := map[string]float64{}, 0.0
	sum, _ := m["summary"].(map[string]any)
	for k, v := range sum {
		out[k], _ = v.(float64)
		total += out[k]
	}
	if rows, _ := m["rows"].([]any); m["deviation"] != nil || total < 173 || len(rows) != int(total) {
		return nil
	}
	return out
}

// runTartarusOut returns the stdout and exit code of one command.
func runTartarusOut(t *testing.T, bin string, args ...string) ([]byte, int) {
	t.Helper()
	return runTartarusEnv(t, nil, bin, args...)
}

// runTartarusEnv is runTartarusOut with an environment of its own (nil: this one).
func runTartarusEnv(t *testing.T, env []string, bin string, args ...string) ([]byte, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	cmd.Dir = filepath.Join("..", "..") // audit and doctor read the repo they run in
	out, err := cmd.Output()
	if _, exited := err.(*exec.ExitError); err != nil && !exited {
		t.Fatal(err)
	}
	return out, cmd.ProcessState.ExitCode()
}

// TestStackReportE2E (CP 9.10): the stack report of every core slice lists its
// entries, and none is over its budget (the gate passes).
func TestStackReportE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	cores, err := filepath.Glob(filepath.Join(root, "core", "*", contract.ManifestFilename))
	if err != nil || len(cores) < 32 {
		t.Fatalf("found %d core slices (%v)", len(cores), err)
	}
	// One mirror of every slice: some spill through a slice that is no dep.
	mirror := t.TempDir()
	for _, manifest := range cores {
		copyLockedSlice(t, filepath.Dir(manifest), filepath.Join(mirror, "core", filepath.Base(filepath.Dir(manifest))))
	}
	for _, manifest := range cores {
		name := filepath.Base(filepath.Dir(manifest))
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, rep, raw := runTartarusJSON(t, bin, "check", filepath.Join(mirror, "core", name), "--phase", "verify", "--only", "L1-tartarus-lint", "--image", image, "--json")
			if code != 0 || rep.Stack == nil || len(rep.Stack.ByEntry) == 0 {
				t.Errorf("no stack.by_entry (exit %d):\n%.1500s", code, raw)
			}
		})
	}
}

// TestSecondCheckIsCachedE2E (CP 5.6): a second check of an unchanged slice
// runs no gate and takes under a second (the best of three, since other tests
// share the CPUs).
func TestSecondCheckIsCachedE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	mirror := t.TempDir()
	src := filepath.Join(root, "core", "t_lock")
	dir := filepath.Join(mirror, "core", "t_lock")
	copyLockedSlice(t, src, dir)
	mirrorFixtureDeps(t, root, mirror, src, map[string]bool{})
	check := func() (diag.Report, time.Duration) {
		start := time.Now()
		// make verify-run audits 5% of the reused results: an audited gate runs
		// again. This test asks whether results are reused at all.
		code, rep, raw := runTartarusJSONEnv(t, []string{"TARTARUS_CACHE_AUDIT=0"}, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
		if code != 0 {
			t.Fatalf("core/t_lock fails:\n%s", raw)
		}
		return rep, time.Since(start)
	}
	first, _ := check()
	best := time.Hour
	for range 3 {
		rep, took := check()
		best = min(best, took)
		if len(rep.Gates) < 20 || len(rep.Gates) != len(first.Gates) {
			t.Errorf("a cached check reports %d gates, the first %d", len(rep.Gates), len(first.Gates))
		}
		for _, g := range rep.Gates {
			if g.Status != diag.StatusSkipped && !strings.HasSuffix(g.Summary, "cached)") && g.Summary != "cached" {
				t.Errorf("gate %s ran again: %q", g.Name, g.Summary)
			}
		}
	}
	if best >= time.Second {
		t.Errorf("a cached check took %s, want under 1s", best)
	}
	t.Logf("cached check: %s", best)
}

// TestMCPCheckE2E (CP 1.8): tools/call check on a real failing fixture is an
// error that carries the report; on a real passing slice it is none.
func TestMCPCheckE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	bad := filepath.Join(t.TempDir(), "03_recursion")
	copyDir(t, filepath.Join(root, "testdata", "negative", "03_recursion"), bad)
	lockSliceDir(t, bad)
	good := filepath.Join(t.TempDir(), "ringbuf")
	copyLockedSlice(t, filepath.Join(root, "examples", "ringbuf"), good)
	var in strings.Builder
	for id, dir := range []string{bad, good} {
		line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": map[string]any{"name": "check", "arguments": map[string]any{"dir": dir}}})
		if err != nil {
			t.Fatal(err)
		}
		in.Write(append(line, '\n'))
	}
	cmd := exec.Command(bin, "mcp")
	cmd.Env = append(os.Environ(), "TARTARUS_IMAGE="+image)
	cmd.Stdin = strings.NewReader(in.String())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	seen := map[int]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var resp struct {
			ID     int
			Result struct {
				IsError bool `json:"isError"`
				Content []struct{ Text string }
			}
		}
		if err := json.Unmarshal([]byte(line), &resp); err != nil || len(resp.Result.Content) == 0 {
			t.Fatalf("%v: %.800s", err, line)
		}
		var rep diag.Report
		if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &rep); err != nil {
			t.Fatalf("the reply carries no report: %v: %.800s", err, line)
		}
		seen[resp.ID] = true
		if want := resp.ID == 0; resp.Result.IsError != want || (rep.Status == diag.StatusPass) == want {
			t.Errorf("slice %d: isError %v with status %s", resp.ID, resp.Result.IsError, rep.Status)
		}
	}
	if len(seen) != 2 || !seen[0] || !seen[1] {
		t.Errorf("got replies for %v, want 0 and 1", seen)
	}
}

// TestAssertSitesArtifactsE2E (CP 5.8): verify, build and export each write the
// slice's assert-sites/2 table, and the export ships it as evidence.
func TestAssertSitesArtifactsE2E(t *testing.T) {
	t.Parallel() // independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := filepath.Join(t.TempDir(), "core", "t_u64")
	copyLockedSlice(t, filepath.Join(root, "core", "t_u64"), dir)
	_ = os.Remove(filepath.Join(dir, "assert_sites.json"))
	out := t.TempDir()
	for _, tc := range []struct {
		file string
		args []string
	}{
		{filepath.Join(dir, "assert_sites.json"), []string{"check", dir, "--phase", "verify"}},
		{filepath.Join(out, "build", "assert_sites.json"), []string{"build", dir, "--target", "native", "--out", filepath.Join(out, "build")}},
		{filepath.Join(out, "export", "evidence", "assert_sites.json"), []string{"export", dir, "--out", filepath.Join(out, "export")}},
	} {
		raw, code := runTartarusOut(t, bin, append(tc.args, "--image", image, "--json")...)
		if code != 0 {
			t.Errorf("%s exits %d:\n%.800s", tc.args[0], code, raw)
		}
		var table struct {
			Schema, Image string
			Sites         map[string]any
		}
		if data, err := os.ReadFile(tc.file); err != nil {
			t.Errorf("%s wrote no table: %v\n%.800s", tc.args[0], err, raw)
		} else if err := json.Unmarshal(data, &table); err != nil || table.Schema != "assert-sites/2" || table.Image != "t_u64" || len(table.Sites) == 0 {
			t.Errorf("%s: table %q of %q with %d sites (%v)", tc.args[0], table.Schema, table.Image, len(table.Sites), err)
		}
	}
}
