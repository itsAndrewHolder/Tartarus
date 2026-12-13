package export

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

const bytesSliceManifest = `{
  "schema_version": 1,
  "name": "bytesview",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "CP 7.9 export fixture for the t_bytes_t view types",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "static",
  "header": "bytesview.h",
  "sources": ["bytesview.c"],
  "tests": ["test_bytesview.c"],
  "unverified_boundary": "Test fixture boundary",
  "max_retries": 10,
  "max_amendments": 3
}
`

const bytesSliceHeader = `#ifndef BYTESVIEW_H
#define BYTESVIEW_H

#include "tartarus.h"

/* Add up the bytes of v (0 for an empty view). */
t_u32 bytesview_sum(t_bytes_t v);

/* Set every byte of m to b and return m as a read-only view. */
t_bytes_t bytesview_fill(t_bytes_mut_t m, t_u8 b);

#endif /* BYTESVIEW_H */
`

const bytesSliceSource = `#include "bytesview.h"

t_u32 bytesview_sum(t_bytes_t v)
{
    t_u32 s = 0U;
    t_u32 i;

    for (i = 0U; i < v.len; ++i) {
        s += (t_u32)v.ptr[i];
    }
    return s;
}

t_bytes_t bytesview_fill(t_bytes_mut_t m, t_u8 b)
{
    t_bytes_t v;
    t_u32 i;

    for (i = 0U; i < m.len; ++i) {
        m.ptr[i] = b;
    }
    v.ptr = m.ptr;
    v.len = m.len;
    return v;
}
`

const bytesSliceTest = `#include "bytesview.h"
int main(void)
{
    static t_u8 buf[4];
    t_bytes_mut_t m;
    t_bytes_t v;

    m.ptr = buf;
    m.len = 4U;
    v = bytesview_fill(m, 3U);
    return (bytesview_sum(v) == 12U) ? 0 : 1;
}
`

// bytesProbe is compiled against each lane's export: the view types exist,
// hold a pointer and a t_u32 length, and the exported slice compiles and
// accepts them.
const bytesProbe = `#include "bytesview.h"

extern int t_sa_bytes_len[(sizeof(((t_bytes_t *)0)->len) == 4U) ? 1 : -1];
extern int t_sa_bytes_mut_len[(sizeof(((t_bytes_mut_t *)0)->len) == 4U) ? 1 : -1];

t_u32 probe_bytes(t_u8 *p, t_u32 n);

t_u32 probe_bytes(t_u8 *p, t_u32 n)
{
    t_bytes_mut_t m;
    t_bytes_t v;

    m.ptr = p;
    m.len = n;
    if (n > 0U) {
        m.ptr[0] = 2U;
    }
    v = bytesview_fill(m, 1U);
    return bytesview_sum(v);
}
`

// typesLaneCompilers holds each lane's image compiler and flags, the way
// its gate builds (CP 7.9 lanes: native x86-64/i386, DOS 16/32 Open Watcom,
// LEON3); typesCompile compiles one file with it to an object under /tmp
// (the export is mounted read-only).
var typesLaneCompilers = map[string]string{
	lanes.LaneX8664GCC:  "gcc -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -I. -c",
	lanes.LaneI386:      "gcc -m32 -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -I. -c",
	lanes.LaneDOS16:     "wcc -ml -za -wx -we -zq -bt=dos -i=/opt/watcom/h -i=.",
	lanes.LaneDOS32:     "wcc386 -za -wx -we -zq -bt=dos -i=/opt/watcom/h -i=.",
	lanes.LaneLeon3Bare: "sparc64-linux-gnu-gcc -m32 -mcpu=v8 -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -ffreestanding -I. -c",
}

func typesCompile(lane, file string) string {
	obj := "/tmp/" + lane + "_" + strings.TrimSuffix(file, ".c") + ".o"
	if lane == lanes.LaneDOS16 || lane == lanes.LaneDOS32 {
		return typesLaneCompilers[lane] + " -fo=" + obj + " " + file
	}
	return typesLaneCompilers[lane] + " " + file + " -o " + obj
}

// TestExportTypesCompile (CP 7.9): every lane's exported tartarus_types.h
// carries the t_bytes_t and t_bytes_mut_t views, and an exported slice that
// takes and returns them compiles with that lane's compiler in the image.
func TestExportTypesCompile(t *testing.T) {
	t.Run("t_bytes_t", func(t *testing.T) {
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			image = "tartarus:dev"
		}
		if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
			t.Skipf("image %s not present: %v", image, err)
		}
		slice := t.TempDir()
		for name, body := range map[string]string{
			"tartarus.json": bytesSliceManifest, "bytesview.h": bytesSliceHeader,
			"bytesview.c": bytesSliceSource, "test_bytesview.c": bytesSliceTest,
		} {
			if name != "tartarus.json" {
				body = "/* @tartarus-file version=" + version.Number + " schema=1 env=freestanding mem=static */\n" + body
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

		root := t.TempDir()
		var script strings.Builder
		script.WriteString("set -u\nfail=0\n")
		order := []string{lanes.LaneX8664GCC, lanes.LaneI386, lanes.LaneDOS16, lanes.LaneDOS32, lanes.LaneLeon3Bare}
		for _, lane := range order {
			out := filepath.Join(root, lane)
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			res, err := Export(Options{SliceDir: slice, OutDir: out, Version: version.Number, Modular: true, Lane: lane})
			if err != nil {
				t.Fatalf("export --lane %s: %v (%s)", lane, err, res.VerifyLog)
			}
			types, err := os.ReadFile(filepath.Join(out, "tartarus_types.h"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"} t_bytes_t;", "} t_bytes_mut_t;", "const t_u8 *ptr;"} {
				if !strings.Contains(string(types), want) {
					t.Fatalf("lane %s: exported tartarus_types.h lacks %q", lane, want)
				}
			}
			// The export ships no tests: the fixture's test goes beside the
			// probe so each lane's compiler also builds a caller that writes
			// through t_bytes_mut_t.
			for name, body := range map[string]string{"probe.c": bytesProbe, "test_bytesview.c": bytesSliceTest} {
				if err := os.WriteFile(filepath.Join(out, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(out, 0o755); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&script, "if (cd %s && %s) >&2; then echo 'COMPILED %s'; else fail=1; fi\n", lane, typesCompile(lane, "probe.c")+" && "+typesCompile(lane, "bytesview.c")+" && "+typesCompile(lane, "test_bytesview.c"), lane)
		}
		script.WriteString("exit $fail\n")
		if err := os.WriteFile(filepath.Join(root, "run.sh"), []byte(script.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(root, 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		stdout, stderr, err := docker.RunToolInSandbox(ctx, image, root, "sh", "run.sh")
		if err != nil {
			t.Fatalf("lane compile failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		for _, lane := range order {
			if !strings.Contains(stdout, "COMPILED "+lane+"\n") {
				t.Errorf("lane %s did not compile:\nstdout:\n%s\nstderr:\n%s", lane, stdout, stderr)
			}
		}
	})
}
