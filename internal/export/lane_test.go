package export

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

const laneSliceManifest = `{
  "schema_version": 1,
  "name": "lanelock",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "CP 5.12 export --lane fixture",
  "env": "hosted",
  "concurrency": "concurrent",
  "memory": "no_alloc",
  "header": "lanelock.h",
  "sources": ["lanelock.c"],
  "tests": ["test_lanelock.c"],
  "unverified_boundary": "Test fixture boundary",
  "max_retries": 10,
  "max_amendments": 3
}
`

const laneSliceHeader = `#ifndef LANELOCK_H
#define LANELOCK_H

#include "tartarus_sync.h"

/* Add one to the shared counter under the lock and return the new value. */
t_u32 lanelock_bump(t_mutex_t *m, t_u32 *counter);

#endif /* LANELOCK_H */
`

const laneSliceSource = `#include "lanelock.h"

t_u32 lanelock_bump(t_mutex_t *m, t_u32 *counter)
{
    t_u32 v;
    t_mutex_lock(m);
    *counter = *counter + 1U;
    v = *counter;
    t_mutex_unlock(m);
    return v;
}
`

const laneSliceTest = `#include "lanelock.h"
int main(void)
{
    t_mutex_t m;
    t_u32 c = 0U;
    if (t_mutex_init(&m) != 0) {
        return 2;
    }
    (void)lanelock_bump(&m, &c);
    t_mutex_destroy(&m);
    return (c == 1U) ? 0 : 1;
}
`

// TestExportLane covers export --lane (CP 5.12): the export ships the
// generated tartarus_types.h and the sync backend of the lane it targets and
// names that lane in its JSON result.
func TestExportLane(t *testing.T) {
	t.Run("types_match_lane", func(t *testing.T) {
		root := filepath.Join("..", "..")
		slice := t.TempDir()
		for name, body := range map[string]string{
			"tartarus.json": laneSliceManifest, "lanelock.h": laneSliceHeader,
			"lanelock.c": laneSliceSource, "test_lanelock.c": laneSliceTest,
		} {
			if name != "tartarus.json" {
				body = "/* @tartarus-file version=" + version.Number + " schema=1 env=hosted mem=no_alloc */\n" + body
			}
			if err := os.WriteFile(filepath.Join(slice, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		m, err := contract.LoadManifest(slice)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := contract.ComputeLock(slice, m)
		if err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteLock(slice, lf); err != nil {
			t.Fatal(err)
		}

		for _, lane := range []string{"", lanes.LaneX8664Clang, lanes.LaneX8664Musl, lanes.LaneSPARCUser, lanes.LaneDOS16} {
			want := lane
			if want == "" {
				want = lanes.HostLane
			}
			out := t.TempDir()
			res, err := Export(Options{SliceDir: slice, OutDir: out, Version: version.Number, Modular: true, Verify: true, Lane: lane})
			if err != nil {
				t.Fatalf("export --lane %q: %v (%s)", lane, err, res.VerifyLog)
			}
			js, _ := json.Marshal(res)
			if res.Lane != want || !strings.Contains(string(js), `"lane":"`+want+`"`) {
				t.Fatalf("export --lane %q: result lane %q, json %s", lane, res.Lane, js)
			}
			got, err := os.ReadFile(filepath.Join(out, "tartarus_types.h"))
			if err != nil {
				t.Fatal(err)
			}
			committed, err := os.ReadFile(filepath.Join(root, "include", "lanes", want, "tartarus_types.h"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(committed) {
				t.Fatalf("lane %s: exported tartarus_types.h differs from include/lanes/%s", want, want)
			}
			l, _ := lanes.Get(want)
			backend, other := "tartarus_sync_single.c", "tartarus_sync_pthreads.c"
			if l.SyncBackend == lanes.SyncPthreads {
				backend, other = other, backend
			}
			if _, err := os.Stat(filepath.Join(out, backend)); err != nil {
				t.Fatalf("lane %s: %s not exported: %v", want, backend, err)
			}
			if _, err := os.Stat(filepath.Join(out, other)); err == nil {
				t.Fatalf("lane %s: exported both sync backends", want)
			}
			// CP 9.11: x86_64-musl defines pointer t_thread_native_t (struct __pthread *)
			// unlike host glibc unsigned long, so the host compiler cannot build musl's ABI;
			// x86_64-clang shares glibc's ABI and builds on the host.
			hostBuilt := want == lanes.HostLane || want == lanes.LaneX8664Clang
			if res.Verified != hostBuilt {
				t.Fatalf("lane %s: verified=%v (log %q)", want, res.Verified, res.VerifyLog)
			}
		}

		_, err = Export(Options{SliceDir: slice, OutDir: t.TempDir(), Version: version.Number, Modular: true, Lane: "pdp11"})
		var ee *ExportError
		if !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-LANE" {
			t.Fatalf("unknown lane: want T-EXPORT-LANE, got %v", err)
		}
	})
}
