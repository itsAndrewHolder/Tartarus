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
	"strings"
	"testing"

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
var proofFixtures = []string{"core/t_os", "core/t_sb", "testdata/hot_assert"}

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

type proofCheck struct {
	report       diag.Report
	sent, reused int
	stored       int
}

// check verifies one slice with a fresh gate cache (L1-L5 always run) and
// the shared proof store.
func (h *proofHarness) check(dir string) proofCheck {
	h.t.Helper()
	// A fresh copy, as make dogfood checks: a slice with a recorded attempt
	// bypasses both caches (the existing --no-cache rule for retries).
	_ = os.Remove(filepath.Join(dir, ".tartarus-state.json"))
	cmd := exec.Command(h.bin, "check", dir, "--phase", "verify", "--json", "--image", h.image)
	cmd.Env = append(os.Environ(), "TARTARUS_CACHE_DIR="+h.t.TempDir(), "TARTARUS_PROOF_DIR="+h.proofs,
		"TARTARUS_PROOF_LOG=1", "TARTARUS_PROOF_CACHE=",
		// make verify-run audits 5% of the reused proofs: an audited proof runs
		// again and is not counted as reused. These tests count the reuse.
		"TARTARUS_CACHE_AUDIT=0")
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

func l5Gate(r diag.Report) diag.GateResult {
	for _, g := range r.Gates {
		if g.Name == "L5-cbmc" {
			return g
		}
	}
	return diag.GateResult{}
}

// TestProofCacheEquivalence: a cold run (empty store) stores proofs; a warm
// run of the same sources at another path with a fresh gate cache reuses
// every one of them, stores nothing, and gives the same verdicts and gate
// summaries.
func TestProofCacheEquivalence(t *testing.T) {
	t.Run("cold_equals_warm", func(t *testing.T) {
		h := newProofHarness(t, "TestProofCacheEquivalence")
		coldRoot, warmRoot := h.workspace(), h.workspace()
		for _, fx := range proofFixtures {
			cold := h.check(filepath.Join(coldRoot, fx))
			if cold.sent != 0 || cold.reused != 0 || cold.stored == 0 {
				t.Fatalf("%s cold: sent %d, reused %d, stored %d (want 0, 0, >0)", fx, cold.sent, cold.reused, cold.stored)
			}
			if l5Gate(cold.report).Status != diag.StatusPass {
				t.Fatalf("%s cold: L5-cbmc %s: %+v", fx, l5Gate(cold.report).Status, cold.report.Diagnostics)
			}
			warm := h.check(filepath.Join(warmRoot, fx))
			if warm.reused != cold.stored || warm.stored != 0 {
				t.Errorf("%s warm: reused %d of %d stored, stored %d more (want all reused, none stored)", fx, warm.reused, cold.stored, warm.stored)
			}
			sameVerdicts(t, fx, cold.report, warm.report)
			t.Logf("%s: %d proofs stored cold, %d reused warm; L5 %s, %q", fx, cold.stored, warm.reused, l5Gate(warm.report).Status, l5Gate(warm.report).Summary)
		}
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
