package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
)

func TestBenchRepeatStability(t *testing.T) {
	t.Run("within_3_percent", func(t *testing.T) {
		// CP 7.15a: a timing test runs in its own invocation (make test-timing).
		if !timing.Selected("TestBenchRepeatStability") {
			t.Skip("timing test: runs alone in make test-timing (-run '^TestBenchRepeatStability$')")
		}
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			t.Skip("set TARTARUS_IMAGE to a rebuilt image to run the native sandbox benchmark")
		}
		dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "ringbuf"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		var medians [3]uint32
		for i := range medians {
			raw, err := docker.RunInSandboxRaw(ctx, image, dir, "bench")
			if err != nil {
				t.Fatal(err)
			}
			var report BenchReport
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatal(err)
			}
			if report.Status != diag.StatusPass || len(report.Benches) != 1 ||
				report.Benches[0].Name != "ringbuf" || report.Benches[0].Median == 0 ||
				report.Benches[0].MBPerSecond <= 0 {
				t.Fatalf("invalid benchmark result: %s", raw)
			}
			medians[i] = report.Benches[0].Median
		}
		low := min(medians[0], medians[1], medians[2])
		high := max(medians[0], medians[1], medians[2])
		spread := float64(high-low) / float64(low) * 100
		t.Logf("ringbuf medians %v ticks, %.2f%% spread", medians, spread)
		if spread > 3 {
			if os.Getenv("TARTARUS_BENCH_ALLOW_NOISY") == "1" {
				t.Skipf("host marked noisy and timing spread exceeded 3%% (%.2f%%)", spread)
			}
			t.Fatalf("benchmark median spread exceeded 3%% (%.2f%%)", spread)
		}
	})
}

func TestBenchRatioStability(t *testing.T) {
	t.Run("within_3_percent", func(t *testing.T) {
		// CP 7.15a: a timing test runs in its own invocation (make test-timing).
		if !timing.Selected("TestBenchRatioStability") {
			t.Skip("timing test: runs alone in make test-timing (-run '^TestBenchRatioStability$')")
		}
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			t.Skip("set TARTARUS_IMAGE to a rebuilt image to run the native sandbox benchmark")
		}
		dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "bench_ok"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		var ratios [3]float64
		for i := range ratios {
			raw, err := docker.RunInSandboxRaw(ctx, image, dir, "bench")
			if err != nil {
				t.Fatal(err)
			}
			var report BenchReport
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatal(err)
			}
			if report.Status != diag.StatusPass || report.BenchOracle == nil || report.BenchOracle.Ratio < 1.0 {
				t.Fatalf("invalid benchmark result: %s", raw)
			}
			ratios[i] = report.BenchOracle.Ratio
		}
		low := min(ratios[0], ratios[1], ratios[2])
		high := max(ratios[0], ratios[1], ratios[2])
		spread := (high - low) / low * 100
		t.Logf("oracle ratios %v, %.2f%% spread", ratios, spread)
		if spread > 3 {
			t.Fatalf("benchmark ratio spread exceeded 3%% (%.2f%%)", spread)
		}
	})
	t.Run("regression", func(t *testing.T) {
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			t.Skip("set TARTARUS_IMAGE to a rebuilt image to run the native sandbox benchmark")
		}
		dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "negative", "bench_regression"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		raw, err := docker.RunInSandboxRaw(ctx, image, dir, "bench")
		if err != nil {
			t.Fatal(err)
		}
		var report BenchReport
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		if report.Status != diag.StatusFail || report.BenchOracle == nil || report.BenchOracle.Ratio >= 1 ||
			len(report.Diagnostics) != 1 || report.Diagnostics[0].RuleID != "T-L4-BENCH-REGRESSION" ||
			len(report.Diagnostics[0].Fingerprint) != 16 {
			t.Fatalf("invalid regression report: %s", raw)
		}
	})

}

func TestBenchOutput(t *testing.T) {
	out, err := parseBenchOutput("bench.c", "unrelated\r\nT_BENCH:foo median=100 p95=125 cpb=2.000000 bytes=50\r\n", 2e9)
	if err != nil || len(out) != 1 || out[0].CyclesPerByte != 2 || out[0].MBPerSecond != 1000 {
		t.Fatalf("parse = %+v, %v", out, err)
	}
	for _, bad := range []string{
		"",
		"T_BENCH:foo median=0 p95=2 cpb=0.000000 bytes=10",
		"T_BENCH:foo median=100 p95=90 cpb=1.000000 bytes=100",
		"T_BENCH:foo median=100 p95=120 cpb=nan bytes=100",
		"T_BENCH:foo median=100 p95=120 cpb=1.000000 bytes=0",
		"T_BENCH:foo median=100 p95=120 cpb=1.000001 bytes=50",
	} {
		if _, err := parseBenchOutput("bench.c", bad, 2e9); err == nil {
			t.Errorf("accepted invalid output %q", bad)
		}
	}
}

// TestBenchWakesCPU (CP 8.24): the bench CPU is kept busy right before every
// timed program, and a wake-up that ends early stops the bench.
func TestBenchWakesCPU(t *testing.T) {
	const program = "T_BENCH:foo median=100 p95=125 cpb=2.000000 bytes=50"
	// The stand-in taskset logs its arguments; $WAKE says how it behaves
	// when asked to spin, and anything else is the timed program.
	fake := func(t *testing.T, wake string) string {
		t.Helper()
		dir := t.TempDir()
		log := filepath.Join(dir, "log")
		script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n*'while :'*) " + wake + " ;;\n*) echo '" + program + "' ;;\nesac\n"
		if err := os.WriteFile(filepath.Join(dir, "taskset"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		return log
	}
	t.Run("order", func(t *testing.T) {
		log := fake(t, "exec sleep 10")
		for range 2 {
			if out, err := executeBench(context.Background(), "", "bench.c", 2e9, "3", []string{"/bench", "arg"}); err != nil || len(out) != 1 {
				t.Fatalf("executeBench = %+v, %v", out, err)
			}
		}
		got, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Repeat("-c 3 sh -c while :; do :; done\n-c 3 /bench arg\n", 2)
		if string(got) != want {
			t.Fatalf("runs on the bench CPU:\n%swant:\n%s", got, want)
		}
	})
	t.Run("early_end_fails", func(t *testing.T) {
		log := fake(t, "exit 0")
		if out, err := executeBench(context.Background(), "", "bench.c", 2e9, "3", []string{"/bench"}); err == nil {
			t.Fatalf("a wake-up that never ran gave a result: %+v", out)
		}
		if got, _ := os.ReadFile(log); strings.Contains(string(got), "/bench") {
			t.Fatalf("the timed program ran after a failed wake-up:\n%s", got)
		}
	})
	// Every timed program starts through runOnBenchCPU: taskset is named for
	// the wake-up, the program, and the counter's calibration, which times
	// no code.
	t.Run("one_way_in", func(t *testing.T) {
		src, err := os.ReadFile("bench.go")
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(src), `"taskset"`); n != 3 {
			t.Fatalf("bench.go names taskset %d times, want 3: start a timed program with runOnBenchCPU", n)
		}
	})
}
