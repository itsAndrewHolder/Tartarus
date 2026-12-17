package export

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/devmap"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

func TestCycleSourcesInAttestationList(t *testing.T) {
	root := filepath.Join("..", "..")
	header, err := os.ReadFile(filepath.Join(root, "include", "tartarus_cycles.h"))
	if err != nil {
		t.Fatal(err)
	}
	// The export ships one lane's tartarus_types.h beside it, so the exported
	// copy includes it by quotes; the repo copy uses <> so the lane include
	// directory selects it (CP 5.12).
	exported := strings.Replace(string(header), "#include <tartarus_types.h>", "#include \"tartarus_types.h\"", 1)
	if exported != TartarusCyclesH {
		t.Fatal("export asset drifted from include/tartarus_cycles.h")
	}
	table, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	report := audit.Build(audit.Inputs{Table: table, Coverage: coverage})
	assets := make(map[string]string)
	if err := cycleRuntimeAssets(func(name, src string) error {
		assets[name] = src
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range report.Rows {
		if row.ID != "Dir 4.2" {
			continue
		}
		// CP 8.21c: the DOS cycle source is C, with its device header.
		for _, path := range []string{"arch/linux/t_os_sys.x86_64.S", "arch/dos/cycles.c", "arch/dos/t_dos_devices.h", "arch/leon3/cycles.c"} {
			isAsm := strings.HasSuffix(path, ".S") || strings.HasSuffix(path, ".asm")
			if slices.Contains(row.Evidence, "runtime assembly for review: "+path) != isAsm {
				t.Errorf("Dir 4.2 lists %s: %v, want %v (only assembly is listed)", path, !isAsm, isAsm)
			}
			raw, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			if assets[path] != string(raw) {
				t.Errorf("modular runtime assets omit or differ from %s", path)
			}
		}
		// The DOS lanes' device objects ship beside cycles.c, exactly as
		// internal/devmap writes them, and no review evidence names them
		// (they hold symbols only, no instructions).
		table, err := devmap.Load()
		if err != nil {
			t.Fatal(err)
		}
		for _, lane := range []string{lanes.LaneDOS16, lanes.LaneDOS32} {
			want, ok, err := table.WatcomOMF(lane)
			if err != nil || !ok {
				t.Fatalf("%s: ok=%v err=%v", lane, ok, err)
			}
			name, err := DeviceObjectAsset(lane)
			if err != nil {
				t.Fatal(err)
			}
			if name != "arch/dos/t_devices_"+lane+".obj" {
				t.Errorf("%s device object ships as %s", lane, name)
			}
			if assets[name] != string(want) {
				t.Errorf("modular runtime assets omit or differ from %s", name)
			}
			for _, ev := range row.Evidence {
				if strings.Contains(ev, name) {
					t.Errorf("Dir 4.2 evidence names the device object %s", name)
				}
			}
		}
		return
	}
	t.Fatal("Dir 4.2 missing from the audit")
}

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
