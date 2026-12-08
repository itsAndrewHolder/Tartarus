package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// TestRuntimesKeepMarker: every runtime that prints the assert marker keeps
// the exact prefix (the contract in docs/runtime-markers.md).
func TestRuntimesKeepMarker(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, rel := range []string{
		"include/tartarus_runtime.c",
		"arch/dos/tartarus_dos_runtime.c",
		"arch/leon3/leon3_runtime.c",
		"internal/export/runtime_assets.go",
	} {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if !strings.Contains(string(b), `"TARTARUS_ASSERT site=`) ||
			!strings.Contains(string(b), "void t_assert_fail(t_u32 site)") {
			t.Errorf("%s is missing the site trap or marker", rel)
		}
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
		if !ok || file != "check.c" || line != site.Line || cond != site.CondText {
			t.Fatalf("decoded (%q, %d, %q, %t)", file, line, cond, ok)
		}
		file, line, cond, ok = ParseAssertMarker("TARTARUS_ASSERT site=00000000\n", table)
		if !ok || file != "" || line != 0 || cond != "" {
			t.Fatalf("unknown site decoded (%q, %d, %q, %t)", file, line, cond, ok)
		}
	})
}
