package gates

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

// TestOsFpEnv (CP 7.16): the floating-point environment has no libc path
// in the seam (<fenv.h> is C99, outside Tier 0), so the generated regops
// t_os_sys_fp_get and t_os_sys_fp_set and the bit table t_os_sys_fp_bits
// get their own hosted oracle, testdata/os_fpenv_oracle.c, the way
// TestOsSignals (internal/slicetest) runs its testdata/os_signal_oracle.c. It links the .S files
// straight from arch/linux and checks them against <fenv.h>: each rounding
// mode's field both ways (libc sets, the word shows the table's value; the
// regop sets, libc's arithmetic rounds that way, x87 too on i386), each
// exception flag both ways, flush-to-zero, and the environment restored.
// On x86_64, and on i386 (-m32 -msse2 -mfpmath=sse, the lane's flags)
// where the host links -m32.
func TestOsFpEnv(t *testing.T) {
	t.Run("round_flags_roundtrip", func(t *testing.T) {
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
			{"i386", lanes.LaneI386, append([]string{"-m32"}, i386FloatArgs...)},
		} {
			dir := t.TempDir()
			bin := filepath.Join(dir, "os_fpenv_"+tc.cpu)
			args := append([]string{}, tc.flags...)
			for _, f := range osHostFlags("gnu99") {
				if strings.HasSuffix(f, filepath.Join("lanes", lanes.LaneX8664GCC)) {
					f = "-I" + filepath.Join(f64Repo, "include", "lanes", tc.lane)
				}
				args = append(args, f)
			}
			args = append(args, fpContractOff, filepath.Join("testdata", "os_fpenv_oracle.c"))
			// CP 8.21b: fp_get, fp_set and the bit table are in the CPU file.
			args = append(args, filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+tc.cpu+".S"))
			args = append(args, "-lm", "-o", bin)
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
			if err != nil || !strings.Contains(string(out), "T_DIFF:os_fpenv_mismatches=0") {
				t.Fatalf("%s: the FP environment oracle disagreed with <fenv.h> (%v):\n%s", tc.cpu, err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			t.Logf("%s: %s", tc.cpu, lines[len(lines)-2])
		}
	})
}
