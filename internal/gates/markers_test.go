package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

func TestAssertMarkerPaths(t *testing.T) {
	cases := []struct {
		in, file, expr string
		line           int
	}{
		{"TARTARUS_ASSERT_FAIL: src/a.c:12: x > 0\n", "src/a.c", "x > 0", 12},
		{"boot ok\nTARTARUS_ASSERT_FAIL: /workspace/src/deep/dir/b.c:7: p != NULL\nexit\n", "/workspace/src/deep/dir/b.c", "p != NULL", 7},
		{"TARTARUS_ASSERT_FAIL: C:\\src\\w.c:33: n < 4", "C:\\src\\w.c", "n < 4", 33},
		{"TARTARUS_ASSERT_FAIL: odd:9:name.c:41: a == b ? 1 : 2", "odd:9:name.c", "a == b ? 1 : 2", 41},
		{"noise TARTARUS_ASSERT_FAIL: c.c:5:", "c.c", "", 5},
		{"TARTARUS_ASSERT_FAIL: first.c:1: a\nTARTARUS_ASSERT_FAIL: second.c:2: b", "first.c", "a", 1},
	}
	for _, c := range cases {
		f, l, e, ok := ParseAssertMarker(c.in)
		if !ok || f != c.file || l != c.line || e != c.expr {
			t.Errorf("ParseAssertMarker(%q) = %q,%d,%q,%v; want %q,%d,%q", c.in, f, l, e, ok, c.file, c.line, c.expr)
		}
	}
	for _, bad := range []string{"", "no marker here", "TARTARUS_ASSERT_FAIL: nolinenumber", "TARTARUS_ASSERT_FAIL: :3: x", "TARTARUS_ASSERT_FAIL: f.c:0: x"} {
		if _, _, _, ok := ParseAssertMarker(bad); ok {
			t.Errorf("ParseAssertMarker(%q) parsed, want ok=false", bad)
		}
	}
}

func TestAssertMarkerCRLF(t *testing.T) {
	f, l, e, ok := ParseAssertMarker("hello\r\nTARTARUS_ASSERT_FAIL: dos\\t.c:88: idx < 8\r\nT_DOS_EXIT=1\r\n")
	if !ok || f != "dos\\t.c" || l != 88 || e != "idx < 8" {
		t.Fatalf("got %q,%d,%q,%v", f, l, e, ok)
	}
	if assertMessage(e) != "assertion failed: idx < 8" || assertMessage("") != "assertion failed" {
		t.Fatal("assertMessage")
	}
}

// TestRuntimesKeepMarker: every runtime that prints the assert marker keeps
// the exact prefix (the contract in docs/runtime-markers.md).
func TestRuntimesKeepMarker(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, rel := range []string{
		"include/tartarus_rt_assert.c", // CP 3.5: the printer the three runtimes share
		"internal/export/export.go",
		"internal/export/runtime_assets.go",
	} {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if !strings.Contains(string(b), `"`+AssertMarkerPrefix+` `) {
			t.Errorf("%s no longer prints %q", rel, AssertMarkerPrefix+" ")
		}
	}
	// CP 3.5: one t_assert_fail for every lane, in the shared printer file;
	// the hosted runtime keeps only its CBMC stub.
	if b, _ := os.ReadFile(filepath.Join(root, "include/tartarus_rt_assert.c")); !strings.Contains(string(b), "\nvoid t_assert_fail(") {
		t.Error("include/tartarus_rt_assert.c no longer defines t_assert_fail")
	}
	for _, rel := range []string{"arch/dos/tartarus_dos_runtime.c", "arch/leon3/leon3_runtime.c"} {
		if b, _ := os.ReadFile(filepath.Join(root, rel)); strings.Contains(string(b), "\nvoid t_assert_fail(") {
			t.Errorf("%s defines its own t_assert_fail; the lanes share include/tartarus_rt_assert.c", rel)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "include/tartarus_runtime.c")); !strings.Contains(string(b), "#ifdef __CPROVER__\nvoid t_assert_fail(") {
		t.Error("include/tartarus_runtime.c: t_assert_fail must be the CBMC-only stub")
	}
	for _, rm := range []struct{ rel, marker string }{
		{"arch/leon3/leon3_runtime.c", "T_LEON3_TRAP:"},
		{"arch/dos/tartarus_dos_runtime.c", "T_DOS_CANARY_CORRUPT"},
		{"arch/dos/tartarus_dos_runtime.c", "T_DOS_FAULT:DIV_BY_ZERO cs="},
	} {
		rel, marker := rm.rel, rm.marker
		b, _ := os.ReadFile(filepath.Join(root, rel))
		if !strings.Contains(string(b), marker) {
			t.Errorf("%s no longer prints %q", rel, marker)
		}
	}
}

func TestParseAssertMarker(t *testing.T) {
	t.Run("site_marker_decoded", func(t *testing.T) {
		table := sites.NewTable("example")
		site := sites.Site{ID: 0xa01234ff, File: "example/check.c", Line: 42, CondText: "len != 0"}
		if err := table.Add(site); err != nil {
			t.Fatal(err)
		}
		file, line, cond, ok := ParseAssertMarker("boot\r\nTARTARUS_ASSERT site=A01234FF\r\n", table)
		if !ok || file != site.File || line != site.Line || cond != site.CondText {
			t.Fatalf("decoded (%q, %d, %q, %t)", file, line, cond, ok)
		}
		file, line, cond, ok = ParseAssertMarker("TARTARUS_ASSERT site=00000000\n", table)
		if !ok || file != "" || line != 0 || cond != "" {
			t.Fatalf("unknown site decoded (%q, %d, %q, %t)", file, line, cond, ok)
		}
	})
}
