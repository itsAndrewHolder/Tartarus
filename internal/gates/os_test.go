package gates

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
	osDir := filepath.Join(f64Repo, "core", "t_os")
	run := func(t *testing.T, backend string) (string, int) {
		bin := filepath.Join(t.TempDir(), "halt")
		args := []string{"-std=c89", "-pedantic-errors", "-O1", "-Wall", "-Wextra", "-Werror",
			"-I" + filepath.Join(f64Repo, "include", "lanes", "x86_64-gcc"), "-I" + filepath.Join(f64Repo, "include"), "-I" + osDir,
			filepath.Join("testdata", "os_halt.c"), filepath.Join(osDir, "t_os.c"), filepath.Join(osDir, backend),
			filepath.Join(f64Repo, "include", "tartarus_runtime.c"), filepath.Join(f64Repo, "include", "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_rt_asm.x86_64.S"), filepath.Join(f64Repo, "arch", "native", "cycles.x86_64.S"),
			filepath.Join(f64Repo, "core", "t_rtmath", "t_rtmath.c"), "-o", bin}
		if backend == "t_os_posix.c" {
			// CP 7.13: the posix backend calls the OS through the seam; the
			// host lane's table says libc for every function.
			wrappers, _ := filepath.Glob(filepath.Join(osDir, "t_os_sys_*_libc.c"))
			args = append(args[:len(args)-2], append(wrappers, "-o", bin)...)
		}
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
	})
	t.Run("none_traps", func(t *testing.T) {
		out, code := run(t, "t_os_none.c")
		if code == 0 || code == 7 || !strings.Contains(out, "T_OS_HALT code=00000007") || strings.Contains(out, "after") {
			t.Errorf("exit %d, output %q; want the trap after T_OS_HALT code=00000007", code, out)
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
