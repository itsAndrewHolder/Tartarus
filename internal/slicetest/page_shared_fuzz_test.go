package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPageSharedModelFuzz (CP 9.9): compiles and runs core/t_page_shared's
// unit test on the x86_64 and i386 host lanes and executes the 20,000-trial
// fuzz model (lock flag, pin counts, leave statuses and frame uniqueness
// against a reference model, with a failing backend) on x86_64.
func TestPageSharedModelFuzz(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	sharedDir := filepath.Join(f64Repo, "core", "t_page_shared")
	pageDir := filepath.Join(f64Repo, "core", "t_page")
	incRoot := filepath.Join(f64Repo, "include")

	baseArgs := func(laneName, typesLane string, extra ...string) []string {
		sharedIncs, sharedSrcs := pageSharedArgs(laneName, false)
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-I" + pageDir}, sharedIncs...)
		args = append(args, "-I"+filepath.Join(incRoot, "lanes", typesLane), "-I"+incRoot,
			filepath.Join(pageDir, "t_page.c"),
			filepath.Join(pageDir, "t_page_release.c"),
			filepath.Join(pageDir, "t_page_lane.c"),
			filepath.Join(f64Repo, "core", "t_rtmath", "t_rtmath.c"),
			filepath.Join(incRoot, "tartarus_runtime.c"),
			filepath.Join(incRoot, "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+laneName+".S"))
		args = append(args, sharedSrcs...)
		return append(args, extra...)
	}

	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "page_shared_test_"+ln.name)
		args := baseArgs(ln.name, ln.types, filepath.Join(sharedDir, "test_t_page_shared.c"), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build test_t_page_shared (%s): %v\n%s", ln.name, err, out)
		}
		if res, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
			t.Fatalf("run test_t_page_shared (%s): %v\n%s", ln.name, err, res)
		}
	}

	fuzzBin := filepath.Join(t.TempDir(), "page_shared_fuzz")
	fuzzArgs := baseArgs("x86_64", "x86_64-gcc",
		filepath.Join(sharedDir, "fuzz_t_page_shared.c"),
		filepath.Join("testdata", "page_shared_model.c"),
		"-o", fuzzBin,
	)
	if out, err := exec.CommandContext(ctx, gcc, fuzzArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build fuzz_t_page_shared: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, fuzzBin).CombinedOutput(); err != nil {
		t.Fatalf("run fuzz_t_page_shared: %v\n%s", err, out)
	}
}
