package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestThreadsHostLifecycle (CP 9.12): exercises core/t_threads on the host
// POSIX toolchain for:
//  1. real POSIX fork() + t_threads_reinit_after_fork + start/join + child exit
//     status (both shutdown-then-fork and fork-before-init, Andrew Ruling 2),
//  2. a stub t_os backend (core/t_os/t_os_none.c) returning T_OS_UNSUPPORTED so
//     t_threads_init returns T_THREADS_UNSUPPORTED cleanly,
//  3. public start/join model fuzzing via fuzz_t_threads.c, and
//  4. bench_t_threads.c emitting both threads_start_join and threads_init.
func TestThreadsHostLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}

	threadsDir := filepath.Join(f64Repo, "core", "t_threads")
	osDir := filepath.Join(f64Repo, "core", "t_os")
	atomicDir := filepath.Join(f64Repo, "core", "t_atomic")
	spinDir := filepath.Join(f64Repo, "core", "t_spinlock")
	ringDir := filepath.Join(f64Repo, "core", "t_ring")
	u64Dir := filepath.Join(f64Repo, "core", "t_u64")
	f64Dir := filepath.Join(f64Repo, "core", "t_f64")
	rtDir := filepath.Join(f64Repo, "core", "t_rtmath")
	incRoot := filepath.Join(f64Repo, "include")

	commonIncludes := []string{
		"-I" + filepath.Join(incRoot, "lanes", lanes.LaneX8664GCC),
		"-I" + incRoot,
		"-I" + threadsDir,
		"-I" + osDir,
		"-I" + atomicDir,
		"-I" + spinDir,
		"-I" + ringDir,
		"-I" + u64Dir,
		"-I" + f64Dir,
	}

	posixOSSources := []string{
		filepath.Join(incRoot, "tartarus_sync_pthreads.c"),
		filepath.Join(osDir, "t_os.c"),
		filepath.Join(osDir, "t_os_posix.c"),
		filepath.Join(osDir, "t_os_threads.c"),
		filepath.Join(osDir, "t_os_topology.c"),
		filepath.Join(osDir, "t_os_sys_open_libc.c"),
		filepath.Join(osDir, "t_os_sys_read_libc.c"),
		filepath.Join(osDir, "t_os_sys_write_libc.c"),
		filepath.Join(osDir, "t_os_sys_close_libc.c"),
		filepath.Join(osDir, "t_os_sys_lseek_libc.c"),
		filepath.Join(osDir, "t_os_sys_unlink_libc.c"),
		filepath.Join(osDir, "t_os_sys_getpid_libc.c"),
		filepath.Join(osDir, "t_os_sys_exit_libc.c"),
		filepath.Join(osDir, "t_os_sys_fcntl_libc.c"),
		filepath.Join(osDir, "t_os_sys_clock_gettime_sys.c"),
		filepath.Join(osDir, "t_os_sys_nanosleep_sys.c"),
		filepath.Join(osDir, "t_os_sys_futex_sys.c"),
		filepath.Join(osDir, "t_os_sys_rt_sigaction_sys.c"),
		filepath.Join(osDir, "t_os_sys_gettid_sys.c"),
		filepath.Join(osDir, "t_os_sys_tgkill_sys.c"),
		filepath.Join(osDir, "t_os_sys_pipe2_sys.c"),
		filepath.Join(osDir, "t_os_sys_socket_sys.c"),
		filepath.Join(osDir, "t_os_sys_bind_sys.c"),
		filepath.Join(osDir, "t_os_sys_listen_sys.c"),
		filepath.Join(osDir, "t_os_sys_accept4_sys.c"),
		filepath.Join(osDir, "t_os_sys_connect_sys.c"),
		filepath.Join(osDir, "t_os_sys_sendto_sys.c"),
		filepath.Join(osDir, "t_os_sys_recvfrom_sys.c"),
		filepath.Join(osDir, "t_os_sys_shutdown_sys.c"),
		filepath.Join(osDir, "t_os_sys_getsockopt_sys.c"),
		filepath.Join(osDir, "t_os_sys_poll_sys.c"),
		filepath.Join(osDir, "t_os_sys_sched_getaffinity_sys.c"),
		filepath.Join(osDir, "t_os_sys_sched_setaffinity_sys.c"),
	}

	sharedSources := []string{
		filepath.Join(threadsDir, "t_threads.c"),
		filepath.Join(atomicDir, "t_atomic.c"),
		filepath.Join(atomicDir, "t_atomic.x86_64.S"),
		filepath.Join(spinDir, "t_spinlock.c"),
		filepath.Join(u64Dir, "t_u64_native.c"),
		filepath.Join(f64Dir, "t_f64_binary64.c"),
		filepath.Join(rtDir, "t_rtmath.c"),
		filepath.Join(incRoot, "tartarus_runtime.c"),
		filepath.Join(incRoot, "tartarus_rt_assert.c"),
		filepath.Join(f64Repo, "arch", "linux", "t_os_sys.x86_64.S"),
	}

	t.Run("fork_reinit", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "threads_fork_test")
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-pthread"}, commonIncludes...)
		args = append(args, sharedSources...)
		args = append(args, posixOSSources...)
		args = append(args, filepath.Join("testdata", "threads_fork_test.c"), "-o", bin)
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build threads_fork_test: %v\n%s", err, out)
		}
		if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
			t.Fatalf("run threads_fork_test: %v\n%s", err, out)
		}
	})

	t.Run("stub_unsupported", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "threads_stub_unsupported")
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-pthread"}, commonIncludes...)
		args = append(args, sharedSources...)
		args = append(args,
			filepath.Join(incRoot, "tartarus_sync_pthreads.c"),
			filepath.Join(osDir, "t_os.c"),
			filepath.Join(osDir, "t_os_threads.c"),
			filepath.Join(osDir, "t_os_topology.c"),
			filepath.Join(osDir, "t_os_none.c"),
			filepath.Join("testdata", "threads_stub_unsupported.c"),
			"-o", bin,
		)
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build threads_stub_unsupported: %v\n%s", err, out)
		}
		if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
			t.Fatalf("run threads_stub_unsupported: %v\n%s", err, out)
		}
	})

	t.Run("model_fuzz", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "threads_fuzz")
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-pthread"}, commonIncludes...)
		args = append(args, sharedSources...)
		args = append(args, posixOSSources...)
		args = append(args,
			filepath.Join(threadsDir, "fuzz_t_threads.c"),
			filepath.Join("testdata", "threads_model.c"),
			"-o", bin,
		)
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build threads_fuzz: %v\n%s", err, out)
		}
		if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
			t.Fatalf("run threads_fuzz: %v\n%s", err, out)
		}
	})

	t.Run("bench", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "threads_bench")
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-pthread"}, commonIncludes...)
		args = append(args, sharedSources...)
		args = append(args, posixOSSources...)
		args = append(args,
			filepath.Join(incRoot, "tartarus_bench.c"),
			filepath.Join(threadsDir, "bench_t_threads.c"),
			"-o", bin,
		)
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build threads_bench: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run threads_bench: %v\n%s", err, out)
		}
		got := string(out)
		for _, want := range []string{"T_BENCH:threads_start_join ", "T_BENCH:threads_init "} {
			if !strings.Contains(got, want) {
				t.Fatalf("bench output missing %q:\n%s", want, got)
			}
		}
		t.Logf("bench output:\n%s", strings.TrimSpace(got))
	})
}
