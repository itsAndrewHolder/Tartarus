package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

func TestBenchRepeatStability(t *testing.T) {
	t.Run("within_3_percent", func(t *testing.T) {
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
