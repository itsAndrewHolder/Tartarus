package gates

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// syncLaneDrivers is how each pthreads lane compiles and runs a probe in the
// image: the lane's own compiler and, for an emulated lane, its runner. The
// i386 lane is compile-only in the pinned image (no 32-bit libgcc or libc to
// link), so it proves the ABI but runs no threads.
var syncLaneDrivers = map[string]struct {
	cc, run string
	links   bool
}{
	lanes.LaneI386:       {"gcc -m32", "", false},
	lanes.LaneX8664GCC:   {"gcc", "", true},
	lanes.LaneX8664Clang: {"clang-20", "", true},
	lanes.LaneX8664Musl:  {"musl-gcc", "", true},
	lanes.LaneSPARCUser:  {"sparc64-linux-gnu-gcc -m32 -mcpu=v8", "qemu-sparc32plus -L " + DefaultSPARC32Sysroot, true},
	// The real-kernel lanes (CP 7.13d) prove the ABI with their own flags;
	// their programs run only on a booted kernel, which is L3-kernel's job.
	lanes.LaneSPARCKernel: {"sparc64-linux-gnu-gcc -m32 -mcpu=v8", "", false},
	lanes.LaneI386Kernel:  {"gcc -m32 -msse2 -mfpmath=sse", "", false},
	// CP 7.13e: the 64-bit SPARC lanes; the kernel row proves the ABI only.
	lanes.LaneSPARC64User:   {"sparc64-linux-gnu-gcc -m64", "qemu-sparc64 -L " + DefaultSPARC64Sysroot, true},
	lanes.LaneSPARC64Kernel: {"sparc64-linux-gnu-gcc -m64", "", false},
}

const syncABIProbe = `#include <pthread.h>
#include <stddef.h>
#include "tartarus_sync.h"
struct t_probe_native_s { char c; pthread_mutex_t m; };
struct t_probe_tier0_s { char c; t_mutex_t m; };
typedef char t_size_ok[(sizeof(pthread_mutex_t) == SIZE && sizeof(t_mutex_t) == SIZE) ? 1 : -1];
typedef char t_align_ok[(offsetof(struct t_probe_native_s, m) == ALIGN &&
                         offsetof(struct t_probe_tier0_s, m) == ALIGN) ? 1 : -1];
`

const syncThreadsProbe = `#include <pthread.h>
#include <stdlib.h>
#include "tartarus_sync.h"

static t_mutex_t g_lock;
static unsigned long g_count;

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

static void *worker(void *arg)
{
    int i;
    (void)arg;
    for (i = 0; i < 20000; ++i) {
        t_mutex_lock(&g_lock);
        g_count = g_count + 1UL;
        t_mutex_unlock(&g_lock);
    }
    return NULL;
}

int main(void)
{
    pthread_t th[4];
    int i;
    if (t_mutex_init(&g_lock) != 0) {
        return 2;
    }
    for (i = 0; i < 4; ++i) {
        if (pthread_create(&th[i], NULL, worker, NULL) != 0) {
            return 3;
        }
    }
    for (i = 0; i < 4; ++i) {
        (void)pthread_join(th[i], NULL);
    }
    t_mutex_destroy(&g_lock);
    return (g_count == 80000UL) ? 0 : 1;
}
`

// TestSyncBackend proves the CP 5.12 sync adapter records: on every pthreads
// lane the registry's mutex size and alignment equal the native
// pthread_mutex_t's and the generated t_mutex_t's, measured with the lane's own
// compiler, and four threads contending on one t_mutex_t through
// tartarus_sync_pthreads.c lose no update.
func TestSyncBackend(t *testing.T) {
	t.Run("abi_and_threads", func(t *testing.T) {
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			image = "tartarus:dev"
		}
		if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
			t.Skipf("image %s not present: %v", image, err)
		}
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		copyDirForMigrateTest(t, filepath.Join(root, "include"), filepath.Join(dir, "include"))
		writeFixtureFile(t, filepath.Join(dir, "abi.c"), syncABIProbe)
		writeFixtureFile(t, filepath.Join(dir, "threads.c"), syncThreadsProbe)

		var script strings.Builder
		script.WriteString("set -u\nfail=0\n")
		var want []string
		for _, l := range lanes.All() {
			if l.SyncBackend != lanes.SyncPthreads {
				continue
			}
			drv, ok := syncLaneDrivers[l.Name]
			if !ok {
				t.Fatalf("pthreads lane %s has no probe driver", l.Name)
			}
			inc := "-I include/lanes/" + l.Name + " -I include"
			// The L4-gcc-O2 profile builds the backend with -fstrict-aliasing
			// -Wstrict-aliasing=2; the probe uses the same flags.
			flags := "-std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -fstrict-aliasing -Wstrict-aliasing=2 " + inc
			fmt.Fprintf(&script, "if %s %s -DSIZE=%dU -DALIGN=%dU -fsyntax-only abi.c; then echo 'ABI %s'; else fail=1; fi\n",
				drv.cc, flags, l.MutexSize, l.MutexAlign, l.Name)
			want = append(want, "ABI "+l.Name)
			if !drv.links {
				continue
			}
			fmt.Fprintf(&script, "if %s %s threads.c include/tartarus_sync_pthreads.c -pthread -o /tmp/t_%s && %s /tmp/t_%s; then echo 'THREADS %s'; else fail=1; fi\n",
				drv.cc, flags, l.Name, drv.run, l.Name, l.Name)
			want = append(want, "THREADS "+l.Name)
		}
		script.WriteString("exit $fail\n")
		writeFixtureFile(t, filepath.Join(dir, "run.sh"), script.String())

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		stdout, stderr, err := docker.RunToolInSandbox(ctx, image, dir, "sh", "run.sh")
		if err != nil {
			t.Fatalf("sync backend probe failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		for _, w := range want {
			if !strings.Contains(stdout, w+"\n") {
				t.Errorf("missing %q in probe output:\n%s", w, stdout)
			}
		}
		if len(want) < 9 {
			t.Fatalf("only %d pthreads checks ran; the registry lost a pthreads lane", len(want))
		}
	})
}
