package gates

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
)

// CP 7.17a image-backed proof-cache tests. Each verifies real slices on the
// image (TARTARUS_IMAGE, default tartarus:dev) through a freshly built
// tartarus binary, one check at a time, so they run only when -run names
// them (timing.Selected), never inside a plain `go test ./...`. Together
// they take about five minutes; the equivalence over every dogfood slice
// is the card's script run (STATE.md, "Found during CP 7.17a").

// proofFixtures cover every L5 path: assembly with backend variants and the
// OS model (t_os), several formal harnesses on dependencies (t_sb), and the
// hot-assert API-boundary runs (testdata/hot_assert).
//
// checks is how many checks a slice with nothing stored may need until every
// question is asked: what a check has no time for, the next one asks (CP 9.13l).
// core/t_os needed a second one from CP 9.13m, which wrote its missing harnesses, to CP
// 9.14a, which proves a program once: 393 s of the 480 s, alone on power-saver.
var proofFixtures = []struct {
	dir    string
	checks int
}{{"core/t_os", 1}, {"core/t_sb", 1}, {"testdata/hot_assert", 1}}

type proofHarness struct {
	t      *testing.T
	bin    string
	image  string
	proofs string
	repo   string
}

func newProofHarness(t *testing.T, name string) *proofHarness {
	t.Helper()
	if !timing.Selected(name) {
		t.Skipf("%s verifies real slices on the image; run it with -run '^%s'", name, name)
	}
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		image = "tartarus:dev"
	}
	if out, err := exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", image).CombinedOutput(); err != nil {
		t.Fatalf("image %s: %v\n%s", image, err, out)
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "tartarus")
	build := exec.Command("go", "build", "-o", bin, "./cmd/tartarus")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tartarus: %v\n%s", err, out)
	}
	// The store is refused under the temp dir (RAM on this host), so the
	// test's store lives in the user cache dir and is removed after.
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cache, "tartarus"), 0o700); err != nil {
		t.Fatal(err)
	}
	proofs, err := os.MkdirTemp(filepath.Join(cache, "tartarus"), "proof-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(proofs) })
	return &proofHarness{t: t, bin: bin, image: image, proofs: proofs, repo: repo}
}

// workspace copies the fixtures as make dogfood does (core/, docs/specs,
// docs/cleanroom, a git root; state files dropped) under a new path.
func (h *proofHarness) workspace() string {
	h.t.Helper()
	root := h.t.TempDir()
	for _, d := range []string{"core", "testdata/hot_assert", "docs/specs", "docs/cleanroom"} {
		src := filepath.Join(h.repo, d)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := copyTree(src, filepath.Join(root, d)); err != nil {
			h.t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		h.t.Fatalf("git init: %v\n%s", err, out)
	}
	return root
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if d.Name() == ".tartarus-state.json" || !d.Type().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, info.Mode().Perm())
	})
}

var durationRe = regexp.MustCompile(`\b[0-9]+(\.[0-9]+)? ?(ms|s)\b`)

var proofLogRe = regexp.MustCompile(`proof cache: \S+: (\d+) record\(s\) sent, (\d+) reused, (\d+) stored`)

// written counts the stored answers of a slice about its written proofs. The
// others are about generated "every input" programs: the program itself, and
// whether an input comes back from it, which names no function.
func (h *proofHarness) written(dir string) int {
	h.t.Helper()
	files, err := filepath.Glob(filepath.Join(h.proofs, "*", filepath.Base(dir), "*.json"))
	if err != nil || len(files) == 0 {
		h.t.Fatalf("%s: no stored answers (%v)", dir, err)
	}
	n := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			h.t.Fatal(err)
		}
		var stored struct{ Record ProofRecord }
		if err := json.Unmarshal(raw, &stored); err != nil || stored.Record.Step == "" {
			h.t.Fatalf("%s: a stored answer without a step (%v)", f, err)
		}
		if stored.Record.Step != "every-input" && !strings.HasPrefix(stored.Record.Stdout, reachedPrefix+"\n") {
			n++
		}
	}
	return n
}

type proofCheck struct {
	report       diag.Report
	sent, reused int
	stored       int
}

// command is a check of one slice with a fresh gate cache (L1-L5 always run) and
// the shared proof store.
func (h *proofHarness) command(dir string) *exec.Cmd {
	cmd := exec.Command(h.bin, "check", dir, "--phase", "verify", "--json", "--image", h.image)
	cmd.Env = append(os.Environ(), "TARTARUS_CACHE_DIR="+h.t.TempDir(), "TARTARUS_PROOF_DIR="+h.proofs,
		"TARTARUS_PROOF_LOG=1", "TARTARUS_PROOF_CACHE=",
		// make verify-run audits 5% of the reused proofs: an audited proof runs
		// again and is not counted as reused. These tests count the reuse.
		"TARTARUS_CACHE_AUDIT=0")
	return cmd
}

// check runs that command to its end.
func (h *proofHarness) check(dir string) proofCheck {
	h.t.Helper()
	// A fresh copy, as make dogfood checks: a slice with a recorded attempt
	// bypasses both caches (the existing --no-cache rule for retries).
	_ = os.Remove(filepath.Join(dir, ".tartarus-state.json"))
	cmd := h.command(dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run() // a failing slice exits non-zero; the report says why
	var run proofCheck
	if err := json.Unmarshal(stdout.Bytes(), &run.report); err != nil {
		h.t.Fatalf("check %s: no JSON report: %v\nstderr:\n%s", dir, err, stderr.String())
	}
	m := proofLogRe.FindStringSubmatch(stderr.String())
	if m == nil {
		h.t.Fatalf("check %s: no proof cache line (protocol 2 image?); report %s: %+v\nstderr:\n%s", dir, run.report.Status, run.report.Diagnostics, stderr.String())
	}
	fmt.Sscan(m[1], &run.sent)
	fmt.Sscan(m[2], &run.reused)
	fmt.Sscan(m[3], &run.stored)
	return run
}

// verdicts is what must not change between a cold and a warm run: the
// report status, and per gate its status, summary, site properties and
// hot-assert records.
type gateVerdict struct {
	Status, Summary  string
	AssertProperties map[string]diag.AssertProperty
	ProvenAsserts    []diag.ProvenAssert
}

// verdicts also returns every diagnostic in full (durations are not
// verdicts and are left out).
func verdicts(r diag.Report) (string, map[string]gateVerdict, []diag.Diagnostic) {
	out := map[string]gateVerdict{}
	for _, g := range r.Gates {
		// Durations in a summary ("boot and run 7.5 s") are not verdicts.
		summary := durationRe.ReplaceAllString(strings.TrimSuffix(g.Summary, " (cached)"), "<t>")
		out[g.Name] = gateVerdict{string(g.Status), summary, g.AssertProperties, g.ProvenAsserts}
	}
	return string(r.Status), out, r.Diagnostics
}

func sameVerdicts(t *testing.T, name string, cold, warm diag.Report) {
	t.Helper()
	cs, cg, cd := verdicts(cold)
	ws, wg, wd := verdicts(warm)
	if cs != ws || !reflect.DeepEqual(cd, wd) {
		t.Errorf("%s: cold %s, warm %s; diagnostics:\ncold %+v\nwarm %+v", name, cs, ws, cd, wd)
	}
	for gate, c := range cg {
		w, ok := wg[gate]
		if !ok {
			t.Errorf("%s: warm run has no gate %s", name, gate)
			continue
		}
		if !reflect.DeepEqual(c, w) {
			t.Errorf("%s %s:\ncold %+v\nwarm %+v", name, gate, c, w)
		}
	}
	if len(cg) != len(wg) {
		t.Errorf("%s: cold %d gates, warm %d", name, len(cg), len(wg))
	}
}

// functionLines is what the report says of each function, one line each, without
// those in except. A program without an answer meets its limit of time or of
// memory first depending on what runs beside it: both read the same here, as in
// scripts/function-proofs.sh.
func functionLines(r diag.Report, except []string) []string {
	f := l5Gate(r).Functions
	if f == nil {
		return nil
	}
	lines := []string{fmt.Sprintf("exported: %d", f.Exported)}
	if len(except) == 0 {
		lines = append(lines, fmt.Sprintf("every input %d, the tests' values %d, not at all %d", f.EveryInput, f.TestValues, f.NotAtAll))
	}
	for _, g := range f.Gaps {
		if !slices.Contains(except, g.Function) {
			lines = append(lines, fmt.Sprintf("%s: %s, %s, %s", g.Function, g.Proved, noAnswerRe.ReplaceAllString(g.Why, "no answer"), g.CoveredBy))
		}
	}
	for _, d := range f.Duties {
		if !slices.Contains(except, d.Function) {
			lines = append(lines, fmt.Sprintf("duty: %+v", d))
		}
	}
	return lines
}

var noAnswerRe = regexp.MustCompile(`(no answer within |the prover (needs more memory|ran out of memory)).*$`)

// openForTime names the functions that the check had no time to ask about.
func openForTime(r diag.Report) []string {
	var out []string
	if f := l5Gate(r).Functions; f != nil {
		for _, g := range f.Gaps {
			if strings.Contains(g.Why, noTimeLeft) {
				out = append(out, g.Function)
			}
		}
	}
	return out
}

func l5Gate(r diag.Report) diag.GateResult {
	for _, g := range r.Gates {
		if g.Name == "L5-cbmc" {
			return g
		}
	}
	return diag.GateResult{}
}

// TestFunctionLines: the comparison below sees a changed answer, a lost function
// and a wrong count, and only the functions that it is told to leave out are out.
func TestFunctionLines(t *testing.T) {
	report := func(everyInput int, gaps ...diag.FunctionGap) diag.Report {
		return diag.Report{Gates: []diag.GateResult{{Name: "L5-cbmc", Functions: &diag.FunctionProofs{Exported: 3, EveryInput: everyInput, Gaps: gaps}}}}
	}
	a := diag.FunctionGap{Function: "a", Proved: diag.ProvedTestValues, Why: "p points to an object"}
	late := diag.FunctionGap{Function: "b", Proved: diag.ProvedTestValues, Why: "it holds, but whether an input comes back from it is open: " + noTimeLeft}
	other, nothing := a, a
	other.Why, nothing.Proved = "another reason", diag.ProvedNothing
	if got := openForTime(report(1, a, late)); !slices.Equal(got, []string{"b"}) {
		t.Errorf("without time: %v", got)
	}
	cold := functionLines(report(1, a, late), []string{"b"})
	if warm := functionLines(report(2, a), []string{"b"}); !slices.Equal(cold, warm) {
		t.Errorf("b is left out, and still\n%v\n%v", cold, warm)
	}
	for name, r := range map[string]diag.Report{"reason": report(2, other), "state": report(2, nothing), "lost": report(3)} {
		if slices.Equal(cold, functionLines(r, []string{"b"})) {
			t.Errorf("%s: not seen", name)
		}
	}
	if slices.Equal(functionLines(report(1, a), nil), functionLines(report(2, a), nil)) {
		t.Error("a wrong count is not seen")
	}
	if slices.Equal(functionLines(report(1, a), nil), functionLines(diag.Report{Gates: []diag.GateResult{{Name: "L5-cbmc", Functions: &diag.FunctionProofs{Exported: 2, EveryInput: 1, Gaps: []diag.FunctionGap{a}}}}}, nil)) {
		t.Error("a function that is no longer counted is not seen")
	}
	duty := report(1, a)
	duty.Gates[0].Functions.Duties = []diag.CallerDuty{{Function: "a", Condition: "p is not null"}}
	if slices.Equal(functionLines(report(1, a), nil), functionLines(duty, nil)) || !slices.Equal(functionLines(report(1, a), []string{"a"}), functionLines(duty, []string{"a"})) {
		t.Error("a duty has to be seen, and left out with its function")
	}
	limit, memory := a, a
	limit.Why, memory.Why = "no answer within 3m30s (backend x)", overItsShare
	if !slices.Equal(functionLines(report(2, limit), nil), functionLines(report(2, memory), nil)) {
		t.Error("the limit of time and that of memory read differently")
	}
}

// TestProofCacheEquivalence: a cold run (empty store) stores proofs; a warm
// run of the same sources at another path with a fresh gate cache reuses
// every one of them, stores nothing, and gives the same verdicts, gate
// summaries and lines about each function.
//
// A cold run that had no time for some functions names them, and one more check
// asks what is left: only generated programs, never a written proof. Whatever the
// first report says of the other functions, which are at least half of them and
// which it worked out itself, is what the reused proofs have to say too.
func TestProofCacheEquivalence(t *testing.T) {
	t.Run("cold_equals_warm", func(t *testing.T) {
		h := newProofHarness(t, "TestProofCacheEquivalence")
		coldRoot, warmRoot := h.workspace(), h.workspace()
		for _, fx := range proofFixtures {
			cold := h.check(filepath.Join(coldRoot, fx.dir))
			if cold.sent != 0 || cold.reused != 0 || cold.stored == 0 {
				t.Fatalf("%s cold: sent %d, reused %d, stored %d (want 0, 0, >0)", fx.dir, cold.sent, cold.reused, cold.stored)
			}
			runs := []proofCheck{cold}
			stored, open, written := cold.stored, openForTime(cold.report), h.written(fx.dir)
			if f := l5Gate(cold.report).Functions; f == nil || 2*len(open) > f.Exported {
				t.Fatalf("%s cold: no time for %v, so too little is left to compare: %+v", fx.dir, open, f)
			}
			for left := open; len(left) > 0; left = openForTime(runs[len(runs)-1].report) {
				t.Logf("%s check %d: %d stored so far, no time for %v", fx.dir, len(runs), stored, left)
				if len(runs) == fx.checks {
					t.Fatalf("%s: %d check(s) with nothing stored have to ask everything", fx.dir, fx.checks)
				}
				next := h.check(filepath.Join(coldRoot, fx.dir))
				if next.reused != stored || next.stored == 0 {
					t.Fatalf("%s check %d: reused %d of %d stored, stored %d more (want all reused, some stored)", fx.dir, len(runs)+1, next.reused, stored, next.stored)
				}
				stored += next.stored
				runs = append(runs, next)
			}
			warm := h.check(filepath.Join(warmRoot, fx.dir))
			if warm.reused != stored || warm.stored != 0 {
				t.Errorf("%s warm: reused %d of %d stored, stored %d more (want all reused, none stored)", fx.dir, warm.reused, stored, warm.stored)
			}
			if now := h.written(fx.dir); now != written {
				t.Errorf("%s: the first check stored %d answers about the written proofs, there are %d now", fx.dir, written, now)
			}
			for n, run := range append(runs, warm) {
				if l5Gate(run.report).Status != diag.StatusPass || l5Gate(run.report).Functions == nil {
					t.Fatalf("%s check %d: L5-cbmc %s: %+v", fx.dir, n+1, l5Gate(run.report).Status, run.report.Diagnostics)
				}
			}
			for n, run := range runs {
				except := open // the first run did not ask about these
				if n > 0 {
					except = nil
				}
				sameVerdicts(t, fx.dir, run.report, warm.report)
				if c, w := functionLines(run.report, except), functionLines(warm.report, except); !slices.Equal(c, w) {
					t.Errorf("%s: what check %d and the warm one say of the functions, without %v:\n%s\nwarm\n%s", fx.dir, n+1, except, strings.Join(c, "\n"), strings.Join(w, "\n"))
				}
			}
			t.Logf("%s: %d proofs stored cold in %d check(s), %d reused warm; L5 %s, %q", fx.dir, stored, len(runs), warm.reused, l5Gate(warm.report).Status, l5Gate(warm.report).Summary)
		}
	})
}

// TestProofCacheCutOff: a check that is cut off fails, and the proofs that it had
// finished are in the store, so the next check takes them from there (CP 9.14a).
func TestProofCacheCutOff(t *testing.T) {
	t.Run("the_next_check_goes_on", func(t *testing.T) {
		h := newProofHarness(t, "TestProofCacheCutOff")
		dir := filepath.Join(h.workspace(), "core", "t_sb")
		stored := func() []string {
			files, err := filepath.Glob(filepath.Join(h.proofs, "*", "t_sb", "*.json"))
			if err != nil {
				t.Fatal(err)
			}
			return files
		}
		cmd := h.command(dir)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		var err error
		for running := true; running && len(stored()) == 0; {
			select {
			case err = <-ended:
				running = false
			case <-time.After(20 * time.Millisecond):
			}
		}
		if cmd.ProcessState != nil {
			t.Fatalf("the check ended (%v) before one of its proofs was in the store", err)
		}
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		if err := <-ended; err == nil {
			t.Fatal("the check was cut off and still passes")
		}
		var cut diag.Report
		if json.Unmarshal(stdout.Bytes(), &cut) == nil && cut.Status == diag.StatusPass {
			t.Fatalf("the check was cut off, and its report passes: %s", stdout.String())
		}
		kept := len(stored())
		next := h.check(dir)
		if next.sent != kept || next.reused != kept || next.stored == 0 {
			t.Errorf("%d proofs were finished; the next check got %d, reused %d and stored %d more", kept, next.sent, next.reused, next.stored)
		}
		if l5Gate(next.report).Status != diag.StatusPass {
			t.Errorf("the next check: L5-cbmc %s: %+v", l5Gate(next.report).Status, next.report.Diagnostics)
		}
		t.Logf("cut off after %d proof(s); the next check proved the other %d", kept, next.stored)
	})
}

// TestProofCacheMutants: after a cold run stores a slice's proofs, a seeded
// bug in that slice's source misses the cache and fails L5; the original
// source then hits again and passes.
func TestProofCacheMutants(t *testing.T) {
	t.Run("seeded_bug_misses_and_fails", func(t *testing.T) {
		h := newProofHarness(t, "TestProofCacheMutants")
		root := h.workspace()
		dir := filepath.Join(root, "testdata", "hot_assert")
		src := filepath.Join(dir, "hot_assert.c")
		cold := h.check(dir)
		if cold.stored == 0 || l5Gate(cold.report).Status != diag.StatusPass {
			t.Fatalf("cold run: stored %d, L5 %s", cold.stored, l5Gate(cold.report).Status)
		}
		orig, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		// The clamp now lets 101 through: its t_hot_assert(r <= 100) fails.
		mutant := strings.Replace(string(orig), "r = (t_u32)100U;", "r = (t_u32)101U;", 1)
		if mutant == string(orig) {
			t.Fatal("mutation site not found in hot_assert.c")
		}
		if err := os.WriteFile(src, []byte(mutant), 0o600); err != nil {
			t.Fatal(err)
		}
		mut := h.check(dir)
		if mut.reused != 0 {
			t.Errorf("mutant reused %d proofs; every program compiles the changed source", mut.reused)
		}
		if g := l5Gate(mut.report); g.Status != diag.StatusFail {
			t.Errorf("mutant: L5-cbmc %s (%s), want fail", g.Status, g.Summary)
		}
		if mut.report.Status == diag.StatusPass {
			t.Error("mutant: the report passed")
		}
		if err := os.WriteFile(src, orig, 0o600); err != nil {
			t.Fatal(err)
		}
		back := h.check(dir)
		if back.reused != cold.stored || l5Gate(back.report).Status != diag.StatusPass {
			t.Errorf("restored source: reused %d of %d, L5 %s", back.reused, cold.stored, l5Gate(back.report).Status)
		}
		sameVerdicts(t, "restored hot_assert", cold.report, back.report)
	})
}
