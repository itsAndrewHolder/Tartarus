package gates

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestOsClocks(t *testing.T) {
	t.Run("monotonic_sleep_wait_notify", func(t *testing.T) {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			t.Skip("native oracle needs the Linux x86_64 lane")
		}
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		osDir := filepath.Join(f64Repo, "core", "t_os")
		run := func(name string, sources []string) string {
			t.Helper()
			dir := t.TempDir()
			bin := filepath.Join(dir, name)
			args := append(osHostFlags("c89"), sources...)
			args = append(args, "-o", bin)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
				t.Fatalf("build %s: %v\n%s", name, err, out)
			}
			cmd := exec.CommandContext(ctx, bin)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("run %s: %v\n%s", name, err, out)
			}
			return string(out)
		}

		sources := append(osHostSources(t, "t_os_posix.c"), filepath.Join(osDir, "test_t_os.c"))
		out := run("t_os", sources)
		if !strings.Contains(out, "T_DIFF:os_time=0") {
			t.Fatalf("native t_os did not complete the time tests: %s", out)
		}
		t.Log("native t_os: 1000 monotonic reads, 2 ms sleep, mismatch, timeout and empty notify passed")

		sources = append(osHostSources(t, "t_os_uart.c"), filepath.Join(osDir, "test_t_os.c"),
			filepath.Join("testdata", "os_uart_native.c"))
		out = run("uart", sources)
		if !strings.Contains(out, "T_DIFF:os_time=0") {
			t.Fatalf("UART t_os did not complete the time tests: %s", out)
		}
		t.Log("UART backend: both clocks report T_OS_UNIT_TICKS; wait and notify return T_OS_UNSUPPORTED")

		oracle := filepath.Join(t.TempDir(), "oracle.o")
		args := append(osHostFlags("gnu99"), "-c", filepath.Join("testdata", "os_clock_oracle.c"), "-o", oracle)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile oracle: %v\n%s", err, out)
		}
		sources = append(osHostSources(t, "t_os_posix.c"), oracle)
		t.Log(strings.TrimSpace(run("oracle", sources)))
	})
}
