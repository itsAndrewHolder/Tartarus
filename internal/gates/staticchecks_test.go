package gates

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestStaticChecksProbe(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TARTARUS_INCLUDE_DIR", filepath.Join(root, "include"))
	fixture := filepath.Join(root, "testdata", "static_checks_ok")
	gcc, _ := lanes.Get(lanes.LaneX8664GCC)
	load := func(t *testing.T, dir string) *contract.Manifest {
		t.Helper()
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	t.Run("probe_fails_with_check_and_lane", func(t *testing.T) {
		dir := filepath.Join(root, "testdata", "negative", "93_static_check_false")
		m := load(t, dir)
		m.Targets = []string{gcc.Name}
		m.StaticChecks = append([]contract.StaticCheck{{Expr: "1", Why: "control"}}, m.StaticChecks...)
		ds, _ := runStaticChecks(context.Background(), newAccount("", dir, gatePlan{}), m)
		if len(ds) != 1 || ds[0].RuleID != staticCheckRule {
			t.Fatalf("expected one static check failure, got %+v", ds)
		}
		for _, want := range []string{"static_checks[1]", "sizeof(struct t_probe_hdr) == 8U", "wire header is 8 bytes", gcc.Name, "error:"} {
			if !strings.Contains(ds[0].Message, want) {
				t.Fatalf("diagnostic missing %q: %s", want, ds[0].Message)
			}
		}
	})

	t.Run("probe_never_exported", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"tartarus.json", "probe.c", "probe.h", "test_probe.c"} {
			raw, err := os.ReadFile(filepath.Join(fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		m := load(t, dir)
		m.Targets = []string{gcc.Name}
		t.Setenv("TMPDIR", t.TempDir())
		if ds, _ := runStaticChecks(context.Background(), newAccount("", dir, gatePlan{}), m); len(ds) != 0 {
			t.Fatalf("positive probe failed: %+v", ds)
		}
		if len(m.AllSources()) != 1 || m.AllSources()[0] != "probe.c" {
			t.Fatalf("unexpected manifest sources: %v", m.AllSources())
		}
		entries, err := os.ReadDir(os.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "tartarus-static-check-") {
				t.Fatalf("probe workspace remains: %s", entry.Name())
			}
		}
		lf, err := contract.ComputeLock(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteLock(dir, lf); err != nil {
			t.Fatal(err)
		}
		if err := contract.WriteManifest(dir, m); err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		result, err := export.Export(export.Options{SliceDir: dir, OutDir: out, Version: version.Number})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range result.Files {
			raw, err := os.ReadFile(filepath.Join(out, name))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "t_sc_probe_") || strings.Contains(string(raw), "static_checks[") {
				t.Fatalf("probe leaked to export: %s", name)
			}
		}
		m.StaticChecks[0].When = map[string]string{"name": gcc.Name}
		if err := contract.VerifyLock(dir, m); err == nil {
			t.Fatal("changed when filter passed lock verification")
		}
	})

	t.Run("empty_expr_rejected", func(t *testing.T) {
		m := load(t, fixture)
		for _, expr := range []string{"", "  ", "/* empty */", ") ? 1 : 1]; typedef char added[("} {
			m.StaticChecks[0].Expr = expr
			if err := m.Validate(fixture); err == nil || !strings.Contains(err.Error(), "static_checks[0].expr") {
				t.Fatalf("expected validation error for %q, got %v", expr, err)
			}
		}
		m.StaticChecks[0].Expr = "1"
		m.StaticChecks[0].When = map[string]string{"typo": "native"}
		if err := m.Validate(fixture); err == nil || !strings.Contains(err.Error(), "unknown lane field") {
			t.Fatalf("expected unknown lane field error, got %v", err)
		}
	})

	t.Run("when_scopes_lanes", func(t *testing.T) {
		m := load(t, fixture)
		m.Targets = []string{gcc.Name}
		m.StaticChecks = append(m.StaticChecks,
			contract.StaticCheck{Expr: "0", Why: "lane selection control", When: map[string]string{"data_model": "LP64", "name": lanes.LaneX8664Clang}},
			contract.StaticCheck{Expr: "0", Why: "lane selection control", When: map[string]string{"data_model": "LP64", "u64_backend": "native", "name": gcc.Name}},
		)
		selected := staticCheckLanes(m)
		if len(selected) != 1 || selected[0].Name != gcc.Name {
			t.Fatalf("unexpected selected lanes: %+v", selected)
		}
		ds, _ := runStaticChecks(context.Background(), newAccount("", fixture, gatePlan{}), m)
		if len(ds) != 1 || !strings.Contains(ds[0].Message, "static_checks[2]") {
			t.Fatalf("expected only the matching failure, got %+v", ds)
		}
	})

	// CP 5.9: with no targets named, every lane the slice runs on is probed.
	t.Run("every_lane_is_selected", func(t *testing.T) {
		m := load(t, fixture)
		m.Targets = nil
		var got []string
		for _, lane := range staticCheckLanes(m) {
			got = append(got, lane.Name)
			probe, indices := staticCheckProbe(fixture, m, lane)
			if len(indices) != len(m.StaticChecks) || !strings.Contains(string(probe), m.StaticChecks[0].Expr) {
				t.Errorf("lane %s probes checks %v of %d:\n%s", lane.Name, indices, len(m.StaticChecks), probe)
			}
		}
		for _, want := range []string{
			lanes.LaneX8664GCC, lanes.LaneX8664Clang, lanes.LaneX8664Musl, lanes.LaneI386, lanes.LaneDOS16, lanes.LaneDOS32,
			lanes.LaneLeon3Bare, lanes.LaneWinLLP64MinGW,
		} {
			if !slices.Contains(got, want) {
				t.Errorf("lane %s is not selected: %v", want, got)
			}
		}
	})

	t.Run("c23_uses_static_assert", func(t *testing.T) {
		m := load(t, fixture)
		portableProbe, _ := staticCheckProbe(fixture, m, gcc)
		if !strings.Contains(portableProbe, "typedef char t_sc_probe_0") {
			t.Fatalf("missing portable probe declaration:\n%s", portableProbe)
		}
		m.Compliance = "c23_strict"
		probe, indices := staticCheckProbe(fixture, m, gcc)
		if len(indices) != 1 || !strings.Contains(probe, "static_assert((sizeof(struct t_probe_hdr) == 16U)") ||
			strings.Contains(probe, "typedef") {
			t.Fatalf("unexpected C23 probe:\n%s", probe)
		}
	})
}
