package gates

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// rtAssertFake stands in for the isolated assembly (CP 3.5): t_rt_write
// accepts at most `chunk` bytes per call on fd 1 or 2 (or fails every call when
// chunk is 0), and t_rt_trap prints what was captured and exits 0. main
// returns 3 if the printer ever comes back from t_rt_trap.
const rtAssertFake = `#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"

static char g_cap[4096];
static unsigned long g_ncap = 0UL;
static unsigned long g_chunk = 1UL;
static unsigned long g_calls = 0UL;

long t_rt_write(int fd, const char *buf, unsigned long n)
{
    unsigned long k = n;
    ++g_calls;
    if (((fd != 1) && (fd != 2)) || (g_chunk == 0UL)) {
        return -4L;
    }
    if (k > g_chunk) {
        k = g_chunk;
    }
    if (g_ncap + k > sizeof g_cap) {
        return -28L;
    }
    memcpy(&g_cap[g_ncap], buf, k);
    g_ncap += k;
    return (long)k;
}

void t_rt_trap(void)
{
    fprintf(stderr, "calls=%lu\n", g_calls);
    fwrite(g_cap, 1U, g_ncap, stdout);
    exit(0);
}

int main(int argc, char **argv)
{
    if ((argc == 2) && (strcmp(argv[1], "emit") == 0)) {
        g_chunk = 3UL;
        t_emit_u32("u", 4294967295UL);
        t_emit_i32("i", -2147483647L - 1L);
        t_emit_i32("j", -5L);
        t_emit_i32((const char *)0, 7L);
        t_rt_trap();
    }
    if (argc != 5) {
        return 2;
    }
    g_chunk = strtoul(argv[4], NULL, 10);
    t_assert_fail(strcmp(argv[1], "-") == 0 ? NULL : argv[1],
                  strtoul(argv[2], NULL, 10),
                  strcmp(argv[3], "-") == 0 ? NULL : argv[3]);
    return 3;
}
`

// TestRtAssertGoldenBytes: the shared printer emits the marker byte for byte
// (docs/runtime-markers.md), survives partial writes, truncates a long file
// name so ":<line>: " still fits and the host parser still locates it, ends
// every line in '\n', and reaches the trap after a bounded number of failed
// writes.
func TestRtAssertGoldenBytes(t *testing.T) {
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake.c")
	if err := os.WriteFile(fake, []byte(rtAssertFake), 0o644); err != nil {
		t.Fatal(err)
	}
	// The hosted runtime is linked too, so its T_DIFF emitters run through
	// the same fake.
	bin := filepath.Join(dir, "rtassert")
	out, err := exec.Command(cc, "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
		"-I"+filepath.Join(root, "include"),
		filepath.Join(root, "include", "tartarus_rt_assert.c"),
		filepath.Join(root, "include", "tartarus_runtime.c"), fake, "-o", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	if got, err := exec.Command(bin, "emit").Output(); err != nil {
		t.Errorf("emit: %v", err)
	} else if want := "T_DIFF:u=4294967295\nT_DIFF:i=-2147483648\nT_DIFF:j=-5\nT_DIFF:anon=7\n"; string(got) != want {
		t.Errorf("emit: got %q\nwant %q", got, want)
	}

	long := strings.Repeat("f", 1000) + ".c"
	cases := []struct {
		name, file, line, expr, chunk string
		want                          string
	}{
		{"guest assert", "gassert.c", "5", "v < 8U", "1",
			"TARTARUS_ASSERT_FAIL: gassert.c:5: v < 8U\n"},
		{"partial writes of 7", "a/b/c.c", "1234", "(x != NULL) && (n > 0U)", "7",
			"TARTARUS_ASSERT_FAIL: a/b/c.c:1234: (x != NULL) && (n > 0U)\n"},
		{"one write", "x.c", "0", "0", "4096",
			"TARTARUS_ASSERT_FAIL: x.c:0: 0\n"},
		{"null file and expr", "-", "42", "-", "3",
			"TARTARUS_ASSERT_FAIL: <unknown>:42: <unknown>\n"},
		{"largest line", "m.c", "18446744073709551615", "e", "5",
			"TARTARUS_ASSERT_FAIL: m.c:18446744073709551615: e\n"},
		{"truncated", long, "9", "kept", "64",
			("TARTARUS_ASSERT_FAIL: " + long)[:448] + ":9: kept\n"},
		{"every write fails", "y.c", "1", "z", "0", ""},
	}
	for _, c := range cases {
		cmd := exec.Command(bin, c.file, c.line, c.expr, c.chunk)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		got, err := cmd.Output()
		if err != nil {
			t.Errorf("%s: printer returned from t_rt_trap or failed: %v (%s)", c.name, err, stderr.String())
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s: got %q\nwant %q", c.name, got, c.want)
		}
		if c.chunk == "0" && !strings.Contains(stderr.String(), "calls=64") {
			t.Errorf("%s: want 64 bounded write attempts, got %q", c.name, stderr.String())
		}
		if c.name == "guest assert" {
			if f, l, e, ok := ParseAssertMarker(string(got)); !ok || f != "gassert.c" || l != 5 || e != "v < 8U" {
				t.Errorf("host parser read %q:%d %q ok=%v", f, l, e, ok)
			}
		}
		if c.name == "truncated" {
			if _, l, e, ok := ParseAssertMarker(string(got)); !ok || l != 9 || e != "kept" {
				t.Errorf("truncated marker: host parser read line %d %q ok=%v", l, e, ok)
			}
		}
	}
}
