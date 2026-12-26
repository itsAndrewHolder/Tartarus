package gates

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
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
	// TextSize is slice code only since CP 8.21c (schema /3): each core's
	// linked .text minus the runtime-only probe's on the same lane.
	TextSize map[string]map[string]uint64   `json:"text_size"`
	AsmCalls map[string]map[string][]string `json:"asm_check_calls"`
}

// runtimeSizeBudget is docs/runtime-size-budget.json (CP 8.21c, Andrew
// 2026-12-17): each lane's runtime size, exact and shrink-only.
type runtimeSizeBudget struct {
	Schema int                       `json:"schema"`
	Probe  string                    `json:"probe"`
	Lanes  map[string]map[string]int `json:"lanes"`
}

// siteAssertRuntimeProbe is the smallest locked slice: its binaries are each
// lane's shared runtime plus a few bytes, so the gate subtracts them to
// measure slice code (CP 8.21c).
const siteAssertRuntimeProbe = "t_rtonly"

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
	if baseline.Schema != "assert-baseline/3" || !strings.HasSuffix(baseline.Form, " macro") {
		t.Fatalf("expected the recorded macro-form baseline, got %q", baseline.Form)
	}
	// One archive of the macro tree, shared by the cores (only the timed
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
	// The runtime-only probe, measured once: its .text is subtracted from
	// every core's, and its sizes must equal the runtime budget exactly.
	var runtimeText map[string]uint64
	if image := os.Getenv("TARTARUS_IMAGE"); image != "" {
		runtimeText = checkRuntimeSizeBudget(t, repo, image)
	}
	t.Run("prototype_cores", func(t *testing.T) {
		for _, name := range []string{"t_sha256", "t_json", "t_lock"} {
			checkSiteAssertCore(t, filepath.Join(repo, "testdata", "site_assert_bench", name), name, baseline, runtimeText, macroDir)
		}
	})
	// The sweep over the live cores is gone (Andrew, 2026-12-22): they have
	// grown functions since the macro tree. CP 9.13g records every core's size.
}

// siteAssertSandbox loads and lock-checks the slice at path and returns its
// absolute directory with the dependency mounts and flags for a verify-only
// run.
func siteAssertSandbox(t *testing.T, path string) (string, *contract.Manifest, []docker.DepMount, []string) {
	t.Helper()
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
	return dir, m, mounts, flags
}

// checkRuntimeSizeBudget measures the runtime-only probe with L4-size, checks
// every lane's sizes against docs/runtime-size-budget.json exactly, and
// returns each lane's runtime .text.
func checkRuntimeSizeBudget(t *testing.T, repo, image string) map[string]uint64 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repo, "docs", "runtime-size-budget.json"))
	if err != nil {
		t.Fatal(err)
	}
	var budget runtimeSizeBudget
	if err := json.Unmarshal(raw, &budget); err != nil {
		t.Fatal(err)
	}
	if budget.Schema != 1 || budget.Probe != "testdata/site_assert_bench/"+siteAssertRuntimeProbe {
		t.Fatalf("runtime-size-budget.json: schema %d, probe %q", budget.Schema, budget.Probe)
	}
	dir, _, mounts, flags := siteAssertSandbox(t, filepath.Join(repo, budget.Probe))
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	report, err := docker.RunInSandboxWithDeps(ctx, image, dir, mounts,
		append([]string{"verify-only", "--gate", sizeGate}, flags...)...)
	cancel()
	sizes := siteAssertGateResult(t, report, err, siteAssertRuntimeProbe, sizeGate).Sizes
	text := map[string]uint64{}
	seen := map[string]bool{}
	for _, size := range sizes {
		text[size.Lane] = size.Text
		want, ok := budget.Lanes[size.Lane]
		if !ok {
			t.Errorf("runtime-size-budget.json has no lane %s: add it (%s .text=%d .rodata=%d .data=%d .bss=%d)",
				size.Lane, size.Lane, size.Text, size.ROData, size.Data, size.BSS)
			continue
		}
		seen[size.Lane] = true
		for _, sec := range []struct {
			name string
			got  uint64
		}{{"text", size.Text}, {"rodata", size.ROData}, {"data", size.Data}, {"bss", size.BSS}} {
			w, ok := want[sec.name]
			switch {
			case !ok || w < 0:
				t.Errorf("runtime-size-budget.json %s has no %s", size.Lane, sec.name)
			case sec.got > uint64(w):
				t.Errorf("runtime %s .%s grew to %d bytes (budget %d): raising the budget is a loosening, a signed ledger entry",
					size.Lane, sec.name, sec.got, w)
			case sec.got < uint64(w):
				t.Errorf("runtime %s .%s shrank to %d bytes (budget %d): lower the budget to %d in this change",
					size.Lane, sec.name, sec.got, w, sec.got)
			}
		}
	}
	for lane := range budget.Lanes {
		if !seen[lane] {
			t.Errorf("runtime-size-budget.json lane %s was not measured", lane)
		}
	}
	if len(text) == 0 {
		t.Fatal("no runtime-only measurements")
	}
	return text
}

func checkSiteAssertCore(t *testing.T, path, name string, baseline assertBaseline, runtimeText map[string]uint64, macroDir func(*testing.T, string) string) {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run the assertion size, disassembly and timed lanes")
	}
	base, ok := baseline.Cores[name]
	if !ok {
		t.Fatalf("missing macro baseline for %s", name)
	}
	dir, _, mounts, flags := siteAssertSandbox(t, path)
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
		rt, measured := runtimeText[size.Lane]
		if !measured || rt > size.Text {
			t.Fatalf("%s/%s: no runtime-only .text to subtract (runtime %d, core %d)", name, size.Lane, rt, size.Text)
		}
		if slice := size.Text - rt; slice > before {
			bigger = true
			t.Errorf("%s/%s slice .text grew from %d to %d bytes (+%d; core %d minus runtime %d)",
				name, size.Lane, before, slice, slice-before, size.Text, rt)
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
	measure := func() ([]float64, []float64) {
		samples = [2][]float64{}
		for round := 0; round < siteAssertPairRounds; round++ {
			for offset := 0; offset < 2; offset++ {
				side := (round + offset) % 2
				samples[side] = append(samples[side], siteAssertBenchMedian(t, image, dirs[side], includes[side]))
			}
		}
		return samples[0], samples[1]
	}
	// CP 8.21l: timing.Judge's rule with its 5% ceiling on the spread, one
	// more measurement above the ceiling, then "timing inconclusive": a
	// failure, never a pass or a skip, as in TestObjConstZeroCostE2E.
	r, tries := timing.JudgeWithRetry(measure)
	t.Logf("%s: macro %.0f ticks, open-code %.0f ticks (medians of %d paired rounds, measurement %d): %s (recorded macro median %d)",
		name, timing.Median(samples[0]), timing.Median(samples[1]), siteAssertPairRounds, tries, r, base.Bench.Median)
	switch r.Verdict {
	case timing.Fail:
		t.Fatalf("%s failed the zero-penalty timing gate: %.4fx is below 1.00x by more than the A/A spread %.2f%%", name, r.Ratio, 100*r.Noise)
	case timing.Inconclusive:
		t.Fatalf("%s failed the zero-penalty timing gate: %s (%s)", name, timing.InconclusiveMessage, r)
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
	// The runner reads a proof harness with the prover's header (CP 9.13m),
	// which the macro tree is too old to have. No timed code includes it.
	const prover = "tartarus_cprover.h"
	if _, err := os.Stat(filepath.Join(out, prover)); errors.Is(err, fs.ErrNotExist) {
		raw, err := os.ReadFile(filepath.Join("..", "..", "include", prover))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, prover), raw, 0o644); err != nil {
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
