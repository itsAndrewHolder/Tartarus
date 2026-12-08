package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/fix"
)

func TestAssertForm(t *testing.T) {
	t.Run("boolean_and_int_fix", func(t *testing.T) {
		dir := t.TempDir()
		const file = "check.c"
		source := "#include <assert.h>\nvoid check(int n) {\n    assert(n > 0);\n    T_ASSERT(n++);\n}\n"
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		var report diag.Report
		m := &contract.Manifest{Sources: []string{file}}
		fix.AttachAssertFormFixes(&report, dir, m)
		plan := fix.Build(report, dir, nil)
		diff, err := plan.Diff(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`+#include "tartarus.h"`, "t_assert(n > 0);", "t_assert((n++) != 0);"} {
			if !strings.Contains(diff, want) {
				t.Fatalf("fix lacks %q:\n%s", want, diff)
			}
		}
		if image := os.Getenv("TARTARUS_IMAGE"); image != "" {
			checkTypedAssertFix(t, image, dir)
		}
	})
	run := func(t *testing.T, relative string) diag.Report {
		t.Helper()
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			t.Skip("requires TARTARUS_IMAGE")
		}
		dir, err := filepath.Abs(filepath.Join("..", "..", relative))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		report, err := docker.RunInSandbox(ctx, image, dir, "verify-fast")
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	t.Run("hot_side_effect_rejected", func(t *testing.T) {
		report := run(t, "testdata/negative/69_assert_form_hot_side_effect")
		for _, d := range report.Diagnostics {
			if d.RuleID == fix.AssertFormRuleID && strings.Contains(d.Message, "side effects") {
				return
			}
		}
		t.Fatalf("missing assertion form diagnostic: %+v", report.Diagnostics)
	})
	t.Run("old_names_still_accepted", func(t *testing.T) {
		report := run(t, "core/t_sha256")
		for _, g := range report.Gates {
			if g.Name == "L1-tartarus-lint" && g.Status == diag.StatusPass {
				return
			}
		}
		t.Fatalf("legacy macro lint failed: %+v", report.Diagnostics)
	})
}

func checkTypedAssertFix(t *testing.T, image, dir string) {
	t.Helper()
	fixture := filepath.Join("..", "..", "testdata", "negative", "69_assert_form_hot_side_effect")
	for _, name := range []string{"check.h", "test_check.c", "tartarus.json"} {
		body, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	source := `#include "check.h"
#include <assert.h>
t_u32 asserthot_check(t_u32 n)
{
    t_bool ready = n != 0;
    T_ASSERT(ready);
    assert(ready);
    return n + 1U;
}
`
	if err := os.WriteFile(filepath.Join(dir, "check.c"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := docker.RunInSandboxRaw(ctx, image, dir, "verify-fast", "--assert-fixes")
	if err != nil {
		t.Fatal(err)
	}
	var report diag.Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	fix.AttachAssertFormFixes(&report, dir, m)
	diff, err := fix.Build(report, dir, fix.LockedFiles(dir, m)).Diff(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(diff, "t_assert(ready);") != 2 || strings.Contains(diff, "t_assert((ready)") {
		t.Fatalf("Boolean typedef was not preserved:\n%s\nfindings: %+v", diff, report.Diagnostics)
	}
}
