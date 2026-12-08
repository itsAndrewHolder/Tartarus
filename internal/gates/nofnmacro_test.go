package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

func TestNoFnMacroRoots(t *testing.T) {
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("requires TARTARUS_IMAGE")
	}
	for _, tc := range []struct {
		name, headerPrefix string
		wantMacro          bool
	}{
		{"owned_roots_reported", "", true},
		{"system_headers_excluded", "#pragma GCC system_header\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fixture := filepath.Join("..", "..", "testdata", "negative", "68_fn_macro_in_include", "slice")
			copyDirForMigrateTest(t, fixture, filepath.Join(dir, "slice"))
			src := filepath.Join(dir, "slice", "fmac.c")
			body, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			original := string(body)
			updated := strings.Replace(original, "../include/owned_macro.h", "../internal/export/generated.h", 1)
			if updated == original {
				t.Fatal("fixture no longer includes the owned macro header")
			}
			writeFixtureFile(t, src, updated)
			header := filepath.Join(dir, "internal", "export", "generated.h")
			writeFixtureFile(t, header, tc.headerPrefix+"#define ADD_IT(x, y) ((x) + (y))\n")
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			report, err := docker.RunInSandbox(ctx, image, dir, "verify-fast",
				"--slice-dir=/workspace/src/slice")
			if err != nil {
				t.Fatal(err)
			}
			wantStatus := diag.StatusPass
			wantCount := 0
			if tc.wantMacro {
				wantStatus = diag.StatusFail
				wantCount = 1
			}
			var lintStatus string
			for _, gate := range report.Gates {
				if gate.Name == "L1-tartarus-lint" {
					lintStatus = gate.Status
				}
			}
			count := 0
			for _, d := range report.Diagnostics {
				if d.RuleID != "T-L1-NO-FN-MACRO" {
					continue
				}
				count++
				if filepath.Base(d.File) != "generated.h" || d.Line != 1 ||
					!strings.Contains(d.Message, "ADD_IT") {
					t.Errorf("unexpected macro diagnostic: %+v", d)
				}
			}
			if lintStatus != wantStatus || count != wantCount {
				t.Fatalf("lint status %q, %d macro diagnostics, want %q and %d: %+v",
					lintStatus, count, wantStatus, wantCount, report.Diagnostics)
			}
		})
	}
}
