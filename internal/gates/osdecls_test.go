package gates

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestOsDeclsProbeFixture (CP 7.12): the doc-os-decls probe re-derived on
// the host. fixture_headers: against fixture headers that declare only
// open, read, write, close and clock_gettime, the probe records those as libc and
// the rest as thunk (a missing header is an error, not a thunk). host_lane:
// the host gcc under the x86_64-gcc lane's flags re-derives the committed
// arch/x86_64-gcc/os_decls.json byte for byte (TARTARUS_UPDATE_OSDECLS=1
// rewrites it). committed_tables: every os_backend=posix lane has a table
// with the file calls qualified and the time and futex calls thunk-only.
// No other lane has a table. The doctor gate
// re-derives every posix lane with its own compiler inside the image.
func TestOsDeclsProbeFixture(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	ctx := context.Background()
	arch := filepath.Join(f64Repo, "arch")

	t.Run("fixture_headers", func(t *testing.T) {
		inc, _ := filepath.Abs(filepath.Join("testdata", "os_decls", "include"))
		_, args := osDeclProbeArgs(lanes.Lane{Name: lanes.LaneX8664GCC})
		got, err := DeriveOSDecls(ctx, t.TempDir(), gcc, append(args, "-nostdinc", "-I"+inc))
		if err != nil {
			t.Fatalf("DeriveOSDecls: %v", err)
		}
		want := map[string]string{
			"open": OSDeclLibc, "read": OSDeclLibc, "write": OSDeclLibc, "close": OSDeclLibc,
			"lseek": OSDeclThunk, "unlink": OSDeclThunk, "getpid": OSDeclThunk, "_exit": OSDeclThunk,
			"clock_gettime": OSDeclLibc, "nanosleep": OSDeclThunk, "futex": OSDeclThunk,
			"rt_sigaction": OSDeclThunk, "gettid": OSDeclThunk, "tgkill": OSDeclThunk, "pipe2": OSDeclThunk,
			// CP 7.17: the socket calls and poll have no libc path; the
			// fixture's fcntl.h declares open only.
			"socket": OSDeclThunk, "bind": OSDeclThunk, "listen": OSDeclThunk, "accept4": OSDeclThunk,
			"connect": OSDeclThunk, "sendto": OSDeclThunk, "recvfrom": OSDeclThunk,
			"shutdown": OSDeclThunk, "getsockopt": OSDeclThunk, "fcntl": OSDeclThunk, "poll": OSDeclThunk,
			"sched_getaffinity": OSDeclThunk, "sched_setaffinity": OSDeclThunk,
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q", k, got[k], v)
			}
		}
		if len(got) != len(osDeclFuncs) {
			t.Errorf("table has %d entries, want %d", len(got), len(osDeclFuncs))
		}
		if bad := osDeclsNeedLibc(got); len(bad) != 23 {
			t.Errorf("osDeclsNeedLibc = %v, want the 23 thunks", bad)
		}
		empty := t.TempDir()
		if _, err := DeriveOSDecls(ctx, t.TempDir(), gcc, append(args, "-nostdinc", "-I"+empty)); err == nil {
			t.Error("missing headers gave a table, want an error")
		}
	})

	t.Run("host_lane", func(t *testing.T) {
		l, _ := lanes.Get(lanes.LaneX8664GCC)
		_, args := osDeclProbeArgs(l)
		table, err := DeriveOSDecls(ctx, t.TempDir(), gcc, args)
		if err != nil {
			t.Fatalf("DeriveOSDecls: %v", err)
		}
		want, err := RenderOSDecls(l.Name, table)
		if err != nil {
			t.Fatal(err)
		}
		path := osDeclsFile(arch, l.Name)
		if os.Getenv("TARTARUS_UPDATE_OSDECLS") == "1" {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read committed table: %v", err)
		}
		if string(got) != string(want) {
			t.Errorf("%s differs from the host probe:\n%s\nwant:\n%s", path, got, want)
		}
	})

	t.Run("committed_tables", func(t *testing.T) {
		for _, l := range lanes.All() {
			path := osDeclsFile(arch, l.Name)
			b, err := os.ReadFile(path)
			if l.OSBackend != lanes.OSPosix {
				if err == nil {
					t.Errorf("lane %s (os_backend %s) has a table %s", l.Name, l.OSBackend, path)
				}
				continue
			}
			if err != nil {
				t.Errorf("lane %s: %v", l.Name, err)
				continue
			}
			var rec map[string]string
			if err := json.Unmarshal(b, &rec); err != nil {
				t.Errorf("lane %s: %v", l.Name, err)
				continue
			}
			if rec["lane"] != l.Name {
				t.Errorf("%s names lane %q", path, rec["lane"])
			}
			for _, f := range osDeclFuncs {
				want := OSDeclLibc
				if f.Header == "time.h" || f.Header == "" {
					want = OSDeclThunk
				}
				if rec[f.Name] != want {
					t.Errorf("lane %s: %s = %q, want %q", l.Name, f.Name, rec[f.Name], want)
				}
			}
			again, err := RenderOSDecls(l.Name, rec)
			if err != nil || string(again) != string(b) {
				t.Errorf("%s is not in rendered form (%v)", path, err)
			}
		}
	})
}
