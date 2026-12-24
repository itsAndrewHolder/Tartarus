package export

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// CycleRuntimeAssets is for attestation_test.go, which is outside the package.
var CycleRuntimeAssets = cycleRuntimeAssets

func TestNativeCycleCounterNondecreasing(t *testing.T) {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		t.Skip("requires native Linux x86")
	}
	cc := findCompiler("gcc", "clang")
	if cc == "" {
		t.Skip("no C compiler")
	}
	root := filepath.Join("..", "..")
	dir := t.TempDir()
	probe := filepath.Join(dir, "probe.c")
	bin := filepath.Join(dir, "probe")
	if err := os.WriteFile(probe, []byte(`
#include <sched.h>
#include "tartarus_cycles.h"

static int read_pair(t_u32 *hi, t_u32 *lo)
{
    unsigned attempt;
    for (attempt = 0U; attempt < 16U; ++attempt) {
        *hi = t_cycles_hi();
        *lo = t_cycles_lo();
        if (*hi == t_cycles_hi()) {
            return 0;
        }
    }
    return 1;
}

int main(void)
{
    cpu_set_t set;
    int cpu;
    t_u32 first_hi;
    t_u32 first_lo;
    t_u32 next_hi;
    t_u32 next_lo;

    if (sched_getaffinity(0, sizeof(set), &set) != 0) {
        return 77;
    }
    for (cpu = 0; cpu < CPU_SETSIZE && !CPU_ISSET(cpu, &set); ++cpu) {
    }
    if (cpu == CPU_SETSIZE) {
        return 77;
    }
    CPU_ZERO(&set);
    CPU_SET(cpu, &set);
    if (sched_setaffinity(0, sizeof(set), &set) != 0) {
        return 77;
    }
    if (read_pair(&first_hi, &first_lo) != 0 || read_pair(&next_hi, &next_lo) != 0) {
        return 1;
    }
    if (first_hi > next_hi || (first_hi == next_hi && first_lo > next_lo)) {
        return 2;
    }
    return 0;
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := []string{"-D_GNU_SOURCE", "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-I" + filepath.Join(root, "include"),
		probe, filepath.Join(root, "arch", "linux", "t_os_sys.x86_64.S"), "-o", bin}
	if runtime.GOARCH == "386" {
		args = append([]string{"-m32"}, args...)
	}
	if out, err := exec.CommandContext(ctx, cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
		var status *exec.ExitError
		if errors.As(err, &status) && status.ExitCode() == 77 {
			t.Skip("cannot pin the cycle probe to one CPU")
		}
		t.Fatalf("run: %v\n%s", err, out)
	}
}
