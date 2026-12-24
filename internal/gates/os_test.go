package gates

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func osHostManifest(t *testing.T) *contract.Manifest {
	t.Helper()
	dir := filepath.Join(f64Repo, "core", "t_os")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.ResolvedDeps, err = contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func osHostFlags(std string) []string {
	return []string{"-std=" + std, "-pedantic-errors", "-O1", "-Wall", "-Wextra", "-Werror",
		"-I" + filepath.Join(f64Repo, "include", "lanes", lanes.LaneX8664GCC),
		"-I" + filepath.Join(f64Repo, "include"),
		"-I" + filepath.Join(f64Repo, "core", "t_os"),
		"-pthread",
		"-I" + filepath.Join(f64Repo, "core", "t_u64"),
		"-I" + filepath.Join(f64Repo, "core", "t_f64")}
}

func osHostSources(t *testing.T, backend string) []string {
	t.Helper()
	dir := filepath.Join(f64Repo, "core", "t_os")
	m := osHostManifest(t)
	var files []string
	if backend == "t_os_posix.c" {
		files = sliceSourcePaths(dir, m, lanes.LaneX8664GCC)
		for _, src := range m.TreeSourcesOnLaneFacts(lanes.Facts(lanes.LaneX8664GCC)) {
			files = append(files, filepath.Join(f64Repo, filepath.FromSlash(src)))
		}
	} else {
		files = []string{filepath.Join(dir, "t_os.c"), filepath.Join(dir, "t_os_threads.c"), filepath.Join(dir, "t_os_topology.c"), filepath.Join(dir, backend)}
	}
	files = append(files, depSourcePaths(m, lanes.LaneX8664GCC)...)
	// CP 8.21b: the CPU file is the lane runtime, linked once.
	return uniquePaths(append(files,
		filepath.Join(f64Repo, "include", "tartarus_runtime.c"),
		filepath.Join(f64Repo, "include", "tartarus_sync_pthreads.c"),
		filepath.Join(f64Repo, "include", "tartarus_rt_assert.c"),
		filepath.Join(f64Repo, "arch", "linux", "t_os_sys.x86_64.S"),
		filepath.Join(f64Repo, "core", "t_rtmath", "t_rtmath.c")))
}

// TestOsSeamAnswers (CP 9.13j): the posix backend over a seam that answers what
// the test says (testdata/os_seam_fake.c stands in for the read and poll
// calls): an interrupted poll is INTR and a refused one ERR_IO, both with
// *ready and every revents 0, an interrupted read is ERR_IO with a count of 0,
// and one read asks the OS for at most 2^30 bytes, as t_os.h says.
func TestOsSeamAnswers(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	bin := filepath.Join(t.TempDir(), "seam")
	args, left := osHostFlags("gnu99"), 0
	for _, src := range osHostSources(t, "t_os_posix.c") {
		if base := filepath.Base(src); strings.HasPrefix(base, "t_os_sys_read_") || strings.HasPrefix(base, "t_os_sys_poll_") {
			left++
			continue
		}
		args = append(args, src)
	}
	if left != 2 {
		t.Fatalf("%d seam files left out, want read and poll", left)
	}
	args = append(args, filepath.Join("testdata", "os_seam_fake.c"), "-o", bin)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "9 checks\nT_DIFF:os_seam_mismatches=0\n") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestOsHalt (CP 7.12): t_os_halt on the host lane. posix: _exit with the
// code, nothing after it runs. none: the backend returns, so t_os_halt
// reports the code and traps (SIGILL on Linux). The uart backend's halt is
// the guest exit marker (arch/dos/t_os_uart.c, arch/leon3/t_os_uart.c),
// which TestRtHaltLinked checks is linked only for its callers.
func TestOsHalt(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	run := func(t *testing.T, backend string) (string, int) {
		bin := filepath.Join(t.TempDir(), "halt")
		args := append(osHostFlags("c89"), osHostSources(t, backend)...)
		args = append(args, filepath.Join("testdata", "os_halt.c"), "-o", bin)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(ctx, bin).CombinedOutput()
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			t.Fatalf("run: %v", err)
		}
		code := 0
		if ee != nil {
			code = ee.ExitCode()
		}
		return string(out), code
	}
	t.Run("posix_exit_status", func(t *testing.T) {
		out, code := run(t, "t_os_posix.c")
		if code != 7 || !strings.Contains(out, "T_DIFF:before=1") || strings.Contains(out, "after") {
			t.Errorf("exit %d, output %q; want 7 and only the line before the halt", code, out)
		}
		// CP 8.21a: the temporary file was still open, so t_os_halt closed
		// it and said so.
		if n, found := osLeakCount(out); !found || n != 1 || !strings.Contains(out, "T_OS_LEAK:1\n") {
			t.Errorf("output %q: want the line T_OS_LEAK:1 before the exit", out)
		}
	})
	t.Run("none_traps", func(t *testing.T) {
		out, code := run(t, "t_os_none.c")
		if code == 0 || code == 7 || !strings.Contains(out, "T_OS_HALT code=00000007") || strings.Contains(out, "after") {
			t.Errorf("exit %d, output %q; want the trap after T_OS_HALT code=00000007", code, out)
		}
		if strings.Contains(out, "T_OS_LEAK") {
			t.Errorf("output %q: the none backend opens nothing, so nothing leaks", out)
		}
	})
}

// TestRtHaltLinked (CP 7.12): the UART lanes link arch/<dir>/t_os_uart.c
// only for a program whose sources call t_rt_halt.
func TestRtHaltLinked(t *testing.T) {
	t.Setenv("TARTARUS_ARCH_DIR", filepath.Join(f64Repo, "arch"))
	osDir := filepath.Join(f64Repo, "core", "t_os")
	for _, dir := range []string{"dos", "leon3"} {
		got := rtHaltRuntimeFor(dir, []string{filepath.Join(osDir, "t_os.c")}, []string{filepath.Join(osDir, "t_os_uart.c")})
		if len(got) != 1 || got[0] != filepath.Join(f64Repo, "arch", dir, "t_os_uart.c") {
			t.Errorf("%s: uart caller links %v", dir, got)
		}
		if got := rtHaltRuntimeFor(dir, []string{filepath.Join(osDir, "t_os.c"), filepath.Join(osDir, "t_os_posix.c")}); len(got) != 0 {
			t.Errorf("%s: no caller still links %v", dir, got)
		}
	}
}

// TestOsModelScoped (CP 7.12): L5 stages the nondeterministic OS only for a
// posix-lane variant that links core/t_os's posix backend; every other
// variant keeps CBMC's own library models.
func TestOsModelScoped(t *testing.T) {
	t.Setenv("TARTARUS_INCLUDE_DIR", filepath.Join("..", "..", "include"))
	posixSrc := []string{"/x/core/t_os/t_os.c", "/x/core/t_os/t_os_posix.c"}
	cases := []struct {
		name   string
		lane   string
		inputs []string
		want   int
	}{
		{"posix_lane_with_backend", "x86_64-gcc", posixSrc, 1},
		{"posix_lane_without_backend", "x86_64-gcc", []string{"/x/core/t_str/t_str.c"}, 0},
		{"uart_lane_with_backend", "leon3-bare", posixSrc, 0},
		{"analysis_lane", "analysis", posixSrc, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := osModelInputs(t.TempDir(), tc.lane, tc.inputs)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tc.want {
				t.Fatalf("osModelInputs(%s) = %v, want %d file(s)", tc.lane, got, tc.want)
			}
			if tc.want == 1 && filepath.Base(got[0]) != "tartarus_cbmc_os.c" {
				t.Fatalf("staged %s", got[0])
			}
		})
	}
}
