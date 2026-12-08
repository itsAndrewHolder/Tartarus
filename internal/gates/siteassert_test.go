package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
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
	t.Run("prototype_cores", func(t *testing.T) {
		for _, name := range []string{"t_sha256", "t_json", "t_lock"} {
			checkSiteAssertCore(t, filepath.Join(repo, "testdata", "site_assert_bench", name), name, baseline, true)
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
				checkSiteAssertCore(t, filepath.Join(repo, "core", entry.Name()), entry.Name(), baseline, false)
			}
		}
	})
}

func checkSiteAssertCore(t *testing.T, path, name string, baseline assertBaseline, requireBench bool) {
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
	ctx, cancel = context.WithTimeout(context.Background(), 150*time.Second)
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, append([]string{"bench"}, flags...)...)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	var bench BenchReport
	if err := json.Unmarshal(raw, &bench); err != nil || bench.Status != diag.StatusPass || len(bench.Benches) != 1 {
		t.Fatalf("invalid %s benchmark report: %s (%v)", name, raw, err)
	}
	median := bench.Benches[0].Median
	if median == 0 {
		t.Fatalf("%s measured a zero benchmark median", name)
	}
	ratio := float64(base.Bench.Median) / float64(median)
	t.Logf("%s median: macro %d ticks, open-code %d ticks, ratio %.6f (A/A [%.6f, %.6f])",
		name, base.Bench.Median, median, ratio, base.AABand.RatioMin, base.AABand.RatioMax)
	if ratio < 1 || ratio < base.AABand.RatioMin {
		t.Fatalf("%s failed the zero-penalty timing gate", name)
	}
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
