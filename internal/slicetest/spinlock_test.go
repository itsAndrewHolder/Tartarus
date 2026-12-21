package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSpinlockModelFuzz (CP 9.8): compiles and runs core/t_spinlock's unit
// test across x86_64 and i386 host lanes (requiring identical T_DIFF traces)
// and executes the 20,000-step fuzz model (linking core/t_spinlock/t_arch_mock.c
// through fuzz_t_spinlock.c) on x86_64.
func TestSpinlockModelFuzz(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}

	spinDir := filepath.Join(f64Repo, "core", "t_spinlock")
	atomicDir := filepath.Join(f64Repo, "core", "t_atomic")
	rtDir := filepath.Join(f64Repo, "core", "t_rtmath")
	incRoot := filepath.Join(f64Repo, "include")

	baseArgs := func(laneName, typesLane string, extra ...string) []string {
		args := []string{
			"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-I" + spinDir,
			"-I" + atomicDir,
			"-I" + filepath.Join(incRoot, "lanes", typesLane), "-I" + incRoot,
			filepath.Join(spinDir, "t_spinlock.c"),
			filepath.Join(atomicDir, "t_atomic.c"),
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
		bin := filepath.Join(t.TempDir(), "spinlock_test_"+ln.name)
		args := baseArgs(ln.name, ln.types, filepath.Join(spinDir, "test_t_spinlock.c"), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build test_t_spinlock (%s): %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run test_t_spinlock (%s): %v\n%s", ln.name, err, res)
		}
		got := string(res)
		for _, want := range []string{
			"T_DIFF:spin_saves=4",
			"T_DIFF:spin_restores=4",
			"T_DIFF:spin_relaxes=0",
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

	fuzzBin := filepath.Join(t.TempDir(), "spinlock_fuzz")
	fuzzArgs := baseArgs("x86_64", "x86_64-gcc",
		filepath.Join(spinDir, "fuzz_t_spinlock.c"),
		filepath.Join("testdata", "spinlock_model.c"),
		"-o", fuzzBin,
	)
	if out, err := exec.CommandContext(ctx, gcc, fuzzArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build fuzz_t_spinlock: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, fuzzBin).CombinedOutput(); err != nil {
		t.Fatalf("run fuzz_t_spinlock: %v\n%s", err, out)
	}
}
