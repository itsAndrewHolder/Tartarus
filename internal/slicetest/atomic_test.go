package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAtomicModelFuzz (CP 9.5, A1): compiles and runs core/t_atomic's unit
// diff test across x86_64 and i386 host lanes (requiring identical T_DIFF
// traces against the C reference twin) and runs the 20,000-step differential
// fuzz model on x86_64.
func TestAtomicModelFuzz(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}

	atomicDir := filepath.Join(f64Repo, "core", "t_atomic")
	rtDir := filepath.Join(f64Repo, "core", "t_rtmath")
	incRoot := filepath.Join(f64Repo, "include")

	baseArgs := func(laneName, typesLane string, extra ...string) []string {
		args := []string{
			"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-I" + atomicDir,
			"-I" + filepath.Join(incRoot, "lanes", typesLane), "-I" + incRoot,
			filepath.Join(atomicDir, "t_atomic.c"),
			filepath.Join(atomicDir, "t_atomic_model.c"),
			filepath.Join(atomicDir, "t_atomic."+laneName+".S"),
			filepath.Join(rtDir, "t_rtmath.c"),
			filepath.Join(incRoot, "tartarus_runtime.c"),
			filepath.Join(incRoot, "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+laneName+".S"),
		}
		return append(args, extra...)
	}

	var refTrace string
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "atomic_test_"+ln.name)
		args := baseArgs(ln.name, ln.types, filepath.Join(atomicDir, "test_t_atomic.c"), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build test_t_atomic (%s): %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run test_t_atomic (%s): %v\n%s", ln.name, err, res)
		}
		got := string(res)
		for _, want := range []string{
			"T_DIFF:atomic_contract=",
			"T_DIFF:atomic_diff_final=",
			"T_DIFF:atomic_diff_acc=",
			"T_DIFF:atomic_done=1",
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

	fuzzBin := filepath.Join(t.TempDir(), "atomic_fuzz")
	fuzzArgs := baseArgs("x86_64", "x86_64-gcc",
		filepath.Join(atomicDir, "fuzz_t_atomic.c"),
		filepath.Join("testdata", "atomic_model.c"),
		"-o", fuzzBin,
	)
	if out, err := exec.CommandContext(ctx, gcc, fuzzArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build fuzz_t_atomic: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, fuzzBin).CombinedOutput(); err != nil {
		t.Fatalf("run fuzz_t_atomic: %v\n%s", err, out)
	}
}
