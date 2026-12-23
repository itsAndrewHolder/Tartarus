package e2e

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/coresize"
)

// TestCoreSizesE2E (CP 9.13g): every core has the size docs/core-size.json
// records, on every lane L4-size measures, made by the recorded compiler. The
// same comparison names the lanes of a core that grew, and is content again
// once the core is recorded with a reason. What a change of the table needs is
// scripts/strictness-check.sh's to judge (kind l).
func TestCoreSizesE2E(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	cores, err := coresize.Cores(root)
	if err != nil {
		t.Fatal(err)
	}
	table, err := coresize.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range table.CheckRows(cores) {
		t.Error(p)
	}
	work := objConstTree(t, root)
	sdk := coresize.HasSDK()
	for name, info := range cores {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := coresize.Measure(context.Background(), bin, image, filepath.Join(work, "core", name))
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range table.CheckSizes(name, info, got, sdk) {
				t.Errorf("%s (a wanted change: make core-sizes-record CORES=%s REASON=\"...\")", p, name)
			}
		})
	}
	t.Run("grown_core_fails", func(t *testing.T) {
		t.Parallel()
		grown := objConstTree(t, root)
		src := filepath.Join(grown, "core", "t_diff", "t_diff.c")
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		more := "\nt_u32 t_diff_more(t_u32 a);\nt_u32 t_diff_more(t_u32 a)\n{\n    return (a * 3U) ^ (a >> 3U);\n}\n"
		if err := os.WriteFile(src, append(raw, more...), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := coresize.Measure(context.Background(), bin, image, filepath.Dir(src))
		if err != nil {
			t.Fatal(err)
		}
		bad := table.CheckSizes("t_diff", cores["t_diff"], got, sdk)
		for lane := range got.Lanes {
			if !slices.ContainsFunc(bad, func(p string) bool { return strings.HasPrefix(p, "t_diff "+lane+" .text grew: ") }) {
				t.Errorf("%s: a core that grew passes: %q", lane, bad)
			}
		}
		now, err := coresize.Cores(grown)
		if err != nil {
			t.Fatal(err)
		}
		if p := table.CheckRows(now); !slices.Contains(p, "t_diff: the core's code changed since its sizes were recorded") {
			t.Errorf("new code with the old digest passes: %q", p)
		}
		if !sdk {
			t.Skip("no Microsoft SDK: win-llp64-clang-cl is not measured, and a record needs every lane")
		}
		next, err := coresize.Parse(table.Format())
		if err != nil {
			t.Fatal(err)
		}
		measured := map[string]coresize.Measured{"t_diff": got}
		if err := next.Record([]string{"t_diff"}, "", now, measured); err == nil {
			t.Error("growth was recorded without a reason")
		}
		if err := next.Record([]string{"t_diff"}, "one more function", now, measured); err != nil {
			t.Fatal(err)
		}
		if p := append(next.CheckRows(now), next.CheckSizes("t_diff", now["t_diff"], got, sdk)...); len(p) != 0 {
			t.Errorf("recorded with a reason, it still fails: %q", p)
		}
	})
}
