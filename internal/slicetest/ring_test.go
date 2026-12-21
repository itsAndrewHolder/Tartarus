package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRingModelFuzz (CP 7.23): compiles and runs core/t_ring's unit test
// across x86_64 and i386 host lanes (requiring identical T_DIFF traces) and
// runs the 40,000-step differential FIFO model fuzzer across varying
// capacities (including non-power-of-two) and multi-byte element sizes.
func TestRingModelFuzz(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}

	ringDir := filepath.Join(f64Repo, "core", "t_ring")
	atomicDir := filepath.Join(f64Repo, "core", "t_atomic")
	rtDir := filepath.Join(f64Repo, "core", "t_rtmath")
	incRoot := filepath.Join(f64Repo, "include")

	baseArgs := func(laneName, typesLane string, extra ...string) []string {
		args := []string{
			"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-I" + ringDir,
			"-I" + atomicDir,
			"-I" + filepath.Join(incRoot, "lanes", typesLane), "-I" + incRoot,
			filepath.Join(ringDir, "t_ring.c"),
			filepath.Join(atomicDir, "t_atomic.c"),
			filepath.Join(atomicDir, "t_atomic."+laneName+".S"),
			filepath.Join(rtDir, "t_rtmath.c"),
			filepath.Join(incRoot, "tartarus_runtime.c"),
			filepath.Join(incRoot, "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+laneName+".S"),
		}
		return append(args, extra...)
	}

	// 1. Run test_t_ring.c on x86_64 and i386 and require identical trace output.
	var refTrace string
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "ring_test_"+ln.name)
		args := baseArgs(ln.name, ln.types, filepath.Join(ringDir, "test_t_ring.c"), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build test_t_ring (%s): %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run test_t_ring (%s): %v\n%s", ln.name, err, res)
		}
		got := string(res)
		for _, want := range []string{
			"T_DIFF:ring_full_cnt=4",
			"T_DIFF:ring_peek0=10",
			"T_DIFF:ring_last_pop=43",
			"T_DIFF:ring_done=1",
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("%s trace missing %q:\n%s", ln.name, want, got)
			}
		}
		if refTrace == "" {
			refTrace = got
		} else if refTrace != got {
			t.Fatalf("%s trace differs from x86_64:\n%s\nvs\n%s", ln.name, got, refTrace)
		}
	}

	// 2. Run 40,000-step differential FIFO model fuzzer on x86_64.
	fuzzBin := filepath.Join(t.TempDir(), "ring_fuzz")
	fuzzArgs := baseArgs("x86_64", "x86_64-gcc",
		filepath.Join(ringDir, "fuzz_t_ring.c"),
		filepath.Join("testdata", "ring_model.c"),
		"-o", fuzzBin,
	)
	if out, err := exec.CommandContext(ctx, gcc, fuzzArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build fuzz_t_ring: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, fuzzBin).CombinedOutput(); err != nil {
		t.Fatalf("run fuzz_t_ring: %v\n%s", err, out)
	}
}
