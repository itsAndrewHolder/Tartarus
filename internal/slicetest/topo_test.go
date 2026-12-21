package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTopoCycleStatus (CP 7.22): compiles and runs core/t_topo's unit test
// (including 3-node cycle member, cycle-with-downstream-tail, and the 300-node
// 900-edge Horkos-shaped DAG) across x86_64 and i386 host lanes (verifying
// identical traces), and runs the 20,000-step differential fuzz model.
func TestTopoCycleStatus(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}

	topoDir := filepath.Join(f64Repo, "core", "t_topo")
	mapDir := filepath.Join(f64Repo, "core", "t_map")
	vecDir := filepath.Join(f64Repo, "core", "t_vec")
	pageDir := filepath.Join(f64Repo, "core", "t_page")
	rtDir := filepath.Join(f64Repo, "core", "t_rtmath")
	incRoot := filepath.Join(f64Repo, "include")

	baseArgs := func(laneName, typesLane string, extra ...string) []string {
		args := []string{
			"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-I" + topoDir, "-I" + mapDir, "-I" + vecDir, "-I" + pageDir,
			"-I" + filepath.Join(incRoot, "lanes", typesLane), "-I" + incRoot,
			filepath.Join(topoDir, "t_topo.c"),
			filepath.Join(mapDir, "t_map.c"),
			filepath.Join(mapDir, "t_map_u32.c"),
			filepath.Join(vecDir, "t_vec.c"),
			filepath.Join(pageDir, "t_page.c"),
			filepath.Join(rtDir, "t_rtmath.c"),
			filepath.Join(incRoot, "tartarus_runtime.c"),
			filepath.Join(incRoot, "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+laneName+".S"),
		}
		// CP 9.9: t_vec is shared; the topo harnesses include the HAL mock.
		sharedIncs, sharedSrcs := pageSharedArgs(laneName, false)
		args = append(append(args, sharedIncs...), sharedSrcs...)
		return append(args, extra...)
	}

	// 1. Run test_t_topo.c on x86_64 and i386 and require identical trace output.
	var refTrace string
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "topo_test_"+ln.name)
		args := baseArgs(ln.name, ln.types, filepath.Join(topoDir, "test_t_topo.c"), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build test_t_topo (%s): %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run test_t_topo (%s): %v\n%s", ln.name, err, res)
		}
		got := string(res)
		for _, want := range []string{
			"T_DIFF:cycle3_member=10",
			"T_DIFF:cycle_tail_member=2",
			"T_DIFF:zeus_nodes=300",
			"T_DIFF:zeus_edges=900",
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

	// 2. Run 20,000-step differential fuzz model on x86_64.
	fuzzBin := filepath.Join(t.TempDir(), "topo_fuzz")
	fuzzArgs := baseArgs("x86_64", "x86_64-gcc",
		filepath.Join(topoDir, "fuzz_t_topo.c"),
		filepath.Join("testdata", "topo_model.c"),
		"-o", fuzzBin,
	)
	if out, err := exec.CommandContext(ctx, gcc, fuzzArgs...).CombinedOutput(); err != nil {
		t.Fatalf("build fuzz_t_topo: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, fuzzBin).CombinedOutput(); err != nil {
		t.Fatalf("run fuzz_t_topo: %v\n%s", err, out)
	}
}
