package gates

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
)

type assertBaseline struct {
	Schema string `json:"schema"`
	Form   string `json:"assert_form"`
	Cores  map[string]struct {
		Bench  BenchResult `json:"bench"`
		AABand BenchAABand `json:"aa_band"`
	} `json:"cores"`
	TextSize map[string]map[string]uint64   `json:"text_size"`
	AsmCalls map[string]map[string][]string `json:"asm_check_calls"`
}

// siteAssertMacroCommit is the last tree on the retired T_ASSERT macro form
// (the parent of CP 5.10, daa97bd). Its cores are benched beside the current
// open-coded ones in one session (Andrew, 2026-12-08): the macro medians
// recorded in assert-baseline.json drifted below 1.00x on the host with no
// code change, and the macro form can no longer be re-recorded.
const siteAssertMacroCommit = "16d4ece"

// siteAssertPairRounds is the number of alternating macro/open-code bench
// pairs per core.
const siteAssertPairRounds = 5

func TestSiteAssertGate(t *testing.T) {
	repo := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(repo, "docs", "bench", "assert-baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseline assertBaseline
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	// The baseline was recorded on the retired macro form (CP 5.7); its
	// assert_form names that form, which no tool recognizes any more.
	if baseline.Schema != "assert-baseline/2" || !strings.HasSuffix(baseline.Form, " macro") {
		t.Fatalf("expected the recorded macro-form baseline, got %q", baseline.Form)
	}
	// One archive of the macro tree, shared by both subtests (only the timed
	// lanes, which need TARTARUS_IMAGE, read it).
	var macroTree string
	if os.Getenv("TARTARUS_IMAGE") != "" {
		macroTree = archiveSiteAssertTree(t, repo, siteAssertMacroCommit)
	}
	macroDir := func(t *testing.T, name string) string {
		t.Helper()
		if macroTree == "" {
			t.Fatal("macro tree not archived")
		}
		return filepath.Join(macroTree, "core", name)
	}
	t.Run("prototype_cores", func(t *testing.T) {
		for _, name := range []string{"t_sha256", "t_json", "t_lock"} {
			checkSiteAssertCore(t, filepath.Join(repo, "testdata", "site_assert_bench", name), name, baseline, true, macroDir)
		}
	})
	t.Run("all_cores", func(t *testing.T) {
		if os.Getenv("TARTARUS_SITE_ASSERT_ALL_CORES") != "1" {
			t.Skip("all-core assertion migration is scheduled for CP 5.10 through CP 5.12")
		}
		entries, err := os.ReadDir(filepath.Join(repo, "core"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				checkSiteAssertCore(t, filepath.Join(repo, "core", entry.Name()), entry.Name(), baseline, false, macroDir)
			}
		}
	})
}

func checkSiteAssertCore(t *testing.T, path, name string, baseline assertBaseline, requireBench bool, macroDir func(*testing.T, string) string) {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run the assertion size, disassembly and timed lanes")
	}
	base, ok := baseline.Cores[name]
	if !ok {
		t.Fatalf("missing macro baseline for %s", name)
	}
	dir, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.VerifyLock(dir, m); err != nil {
		t.Fatal(err)
	}
	resolved, err := contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var mounts []docker.DepMount
	var flags []string
	for _, dep := range resolved {
		mounts = append(mounts, docker.DepMount{Name: dep.Name, HostDir: dep.Dir})
		flags = append(flags, "--dep", dep.Name)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	report, err := docker.RunInSandboxWithDeps(ctx, image, dir, mounts,
		append([]string{"verify-only", "--gate", sizeGate}, flags...)...)
	cancel()
	sizes := siteAssertGateResult(t, report, err, name, sizeGate).Sizes
	bigger := false
	for lane, row := range baseline.TextSize {
		_, exists := row[name]
		if !exists {
			continue
		}
		if !slices.ContainsFunc(sizes, func(size diag.LaneSize) bool { return size.Lane == lane }) {
			t.Fatalf("%s has no text measurement in baseline lane %s", name, lane)
		}
	}
	for _, size := range sizes {
		before, exists := baseline.TextSize[size.Lane][name]
		if !exists {
			t.Fatalf("no macro text size for %s/%s", name, size.Lane)
		}
		if size.Text > before {
			bigger = true
			t.Errorf("%s/%s .text grew from %d to %d bytes (+%d)",
				name, size.Lane, before, size.Text, size.Text-before)
		}
	}
	if len(sizes) == 0 {
		t.Fatalf("no text measurements for %s", name)
	}
	if bigger {
		t.FailNow()
	}

	ctx, cancel = context.WithTimeout(context.Background(), 150*time.Second)
	report, err = docker.RunInSandboxWithDeps(ctx, image, dir, mounts,
		append([]string{"verify-only", "--gate", asmCheckGate}, flags...)...)
	cancel()
	calls := siteAssertGateResult(t, report, err, name, asmCheckGate).AsmCalls
	for lane, row := range baseline.AsmCalls {
		if _, exists := row[name]; exists {
			if _, inspected := calls[lane]; !inspected {
				t.Fatalf("%s has no call inspection in baseline lane %s", name, lane)
			}
		}
	}
	for lane, callees := range calls {
		if _, exists := baseline.AsmCalls[lane][name]; !exists {
			t.Fatalf("no macro call list for %s/%s", name, lane)
		}
		if slices.ContainsFunc(callees, asmAssertCall) {
			t.Fatalf("%s/%s has a surviving assertion call", name, lane)
		}
	}
	if len(calls) == 0 {
		t.Fatalf("no assembly call evidence for %s", name)
	}
	if !requireBench && len(m.Benches) == 0 {
		return
	}
	if base.Bench.Median == 0 || base.AABand.Runs != 20 || base.AABand.RatioMin <= 0 || base.AABand.RatioMax < 1 {
		t.Fatalf("missing macro timing or A/A band for %s", name)
	}
	// CP 7.15a: the timed lane runs in its own invocation (make test-timing);
	// the size and disassembly lanes above run everywhere.
	if !timing.Selected("TestSiteAssertGate") {
		t.Logf("%s: timing runs alone in make test-timing (-run '^TestSiteAssertGate$')", name)
		return
	}
	// Pass (the CP 5.10 noise-aware rule): macro/open-code median ratio
	// >= 1.00x, or below by no more than the larger A/A spread of the two
	// sides, rounds alternating macro,open then open,macro.
	old := macroDir(t, name)
	dirs := [2]string{old, dir}
	// The macro cores need the macro tree's runtime (T_ASSERT and its
	// t_assert_fail ABI), so that side mounts the include directory the
	// image would have been built with at that commit.
	includes := [2]string{siteAssertImageInclude(t, filepath.Dir(filepath.Dir(old))), ""}
	var samples [2][]float64
	for round := 0; round < siteAssertPairRounds; round++ {
		for offset := 0; offset < 2; offset++ {
			side := (round + offset) % 2
			samples[side] = append(samples[side], siteAssertBenchMedian(t, image, dirs[side], includes[side]))
		}
	}
	mid := func(s []float64) float64 {
		s = slices.Clone(s)
		slices.Sort(s)
		return s[len(s)/2]
	}
	spread := func(s []float64) float64 { return (slices.Max(s) - slices.Min(s)) / slices.Min(s) }
	ratio := mid(samples[0]) / mid(samples[1])
	noise := max(spread(samples[0]), spread(samples[1]))
	t.Logf("%s: macro %.0f ticks, open-code %.0f ticks (medians of %d paired rounds), ratio %.4f, A/A spread %.2f%% (recorded macro median %d)",
		name, mid(samples[0]), mid(samples[1]), siteAssertPairRounds, ratio, 100*noise, base.Bench.Median)
	if ratio < 1.0-noise {
		t.Fatalf("%s failed the zero-penalty timing gate: %.4fx is below 1.00x by more than the A/A spread %.2f%%", name, ratio, 100*noise)
	}
}

// archiveSiteAssertTree extracts commit from the repository into a fresh
// directory.
func archiveSiteAssertTree(t *testing.T, repo, commit string) string {
	t.Helper()
	dir := t.TempDir()
	archive := exec.Command("git", "-C", repo, "archive", commit)
	untar := exec.Command("tar", "-x", "-C", dir)
	pipe, err := archive.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	untar.Stdin = pipe
	if err := untar.Start(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Run(); err != nil {
		t.Fatalf("git archive %s: %v", commit, err)
	}
	if err := untar.Wait(); err != nil {
		t.Fatalf("untar %s: %v", commit, err)
	}
	return dir
}

// siteAssertImageInclude assembles tree's /opt/tartarus/include the way
// docker/Dockerfile does (include/ without the LP64-only header, plus the
// t_rtmath sources), once per tree.
func siteAssertImageInclude(t *testing.T, tree string) string {
	t.Helper()
	out := filepath.Join(tree, ".image-include")
	if _, err := os.Stat(out); err == nil {
		return out
	}
	if err := os.CopyFS(out, os.DirFS(filepath.Join(tree, "include"))); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(out, "tartarus_u64opt.h")); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"t_rtmath.c", "t_rtmath.h"} {
		raw, err := os.ReadFile(filepath.Join(tree, "core", "t_rtmath", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, f), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// siteAssertBenchMedian runs the slice's bench in the image with its
// dependencies mounted (and, when include is set, that directory over the
// image's runtime headers) and returns its single workload's median in ticks.
func siteAssertBenchMedian(t *testing.T, image, dir, include string) float64 {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var mounts []docker.DepMount
	var flags []string
	for _, dep := range resolved {
		mounts = append(mounts, docker.DepMount{Name: dep.Name, HostDir: dep.Dir})
		flags = append(flags, "--dep", dep.Name)
	}
	if include != "" {
		mounts = append(mounts, docker.DepMount{Name: "runtime-include", HostDir: include, Target: docker.ImageIncludeDir})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, append([]string{"bench"}, flags...)...)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	var bench BenchReport
	if err := json.Unmarshal(raw, &bench); err != nil || bench.Status != diag.StatusPass || len(bench.Benches) != 1 || bench.Benches[0].Median == 0 {
		t.Fatalf("invalid benchmark report for %s: %s (%v)", dir, raw, err)
	}
	return float64(bench.Benches[0].Median)
}

func siteAssertGateResult(t *testing.T, report diag.Report, err error, core, name string) diag.GateResult {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	for _, gate := range report.Gates {
		if gate.Name == name && gate.Status == diag.StatusPass {
			return gate
		}
	}
	t.Fatalf("%s did not pass %s: %+v", core, name, report.Diagnostics)
	return diag.GateResult{}
}
