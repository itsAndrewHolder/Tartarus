package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestOsSignals (CP 7.15): rt_sigaction, tgkill and pipe2 have no libc path
// in the seam (no strict-C89 declaration anywhere), so their thunks, the
// generated signal tables, the handler bodies and the restorer get their
// own hosted oracle, testdata/os_signal_oracle.c, the way TestOsClocks
// runs internal/gates/testdata/os_clock_oracle.c. It links the .S files straight from
// arch/linux and checks them against libc: the signal numbers, records
// installed by the thunk and read back by libc and the other way round
// (handler body, SA_RESTORER, SIG_IGN, SIG_DFL), a raise that sets the
// registered flag and a second raise that coalesces into it, an empty
// slot that sets nothing, tgkill's ESRCH for a reaped child, the refusals
// (mask size 4, SIGKILL), and a write to a pipe with no reader under the
// IGN record: EPIPE, and the process lives. On x86_64, and on i386 where
// the host links -m32.
func TestOsSignals(t *testing.T) {
	t.Run("raise_coalesce_unwatch_pipe", func(t *testing.T) {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			t.Skip("the oracle needs a Linux x86_64 host")
		}
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		for _, tc := range []struct {
			cpu, lane string
			flags     []string
		}{
			{"x86_64", lanes.LaneX8664GCC, nil},
			{"i386", lanes.LaneI386, []string{"-m32"}},
		} {
			dir := t.TempDir()
			bin := filepath.Join(dir, "os_signal_"+tc.cpu)
			args := append([]string{}, tc.flags...)
			for _, f := range osHostFlags("gnu99") {
				if strings.HasSuffix(f, filepath.Join("lanes", lanes.LaneX8664GCC)) {
					f = "-I" + filepath.Join(f64Repo, "include", "lanes", tc.lane)
				}
				args = append(args, f)
			}
			args = append(args, filepath.Join("testdata", "os_signal_oracle.c"))
			// CP 8.21b: the CPU's one file (handler entries, restorer, tables,
			// the system-call entry) and the calls' generated C bindings.
			args = append(args, filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+tc.cpu+".S"))
			for _, stem := range []string{"rt_sigaction", "gettid", "tgkill", "pipe2", "getpid", "write"} {
				args = append(args, filepath.Join(f64Repo, "core", "t_os", "t_os_sys_"+stem+"_sys.c"))
			}
			args = append(args, "-o", bin)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
				cancel()
				if tc.flags != nil {
					skipIfHostLacksM32(t, out)
				}
				t.Fatalf("%s: build the oracle: %v\n%s", tc.cpu, err, out)
			}
			cmd := exec.CommandContext(ctx, bin)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			cancel()
			if err != nil || !strings.Contains(string(out), "T_DIFF:os_signal_mismatches=0") {
				t.Fatalf("%s: the signal oracle disagreed with libc (%v):\n%s", tc.cpu, err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			t.Logf("%s: %s", tc.cpu, lines[len(lines)-2])
		}
	})
}
