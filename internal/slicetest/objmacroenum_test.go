package slicetest

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// TestObjMacroEnumRule (CP 5.12a) runs the real tartarus-lint on fixture 97:
// T-L1-OBJ-MACRO-ENUM fires on an object-like constant macro and names its
// file and line, stays quiet on the five kept names (_POSIX_C_SOURCE and the
// four LEON3 MMIO macros, which never fit an enum), and does not fire in a
// triage-exempt slice: exemption is by triage class, never by path.
func TestObjMacroEnumRule(t *testing.T) {
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("requires TARTARUS_IMAGE")
	}
	const rule = "T-L1-OBJ-MACRO-ENUM"
	fixture := filepath.Join("..", "..", "testdata", "negative", "97_obj_macro_int_constant")
	kept := "#define _POSIX_C_SOURCE 200809L\n" +
		"#define APBUART0_BASE 0x80000100UL\n" +
		"#define APBUART_DATA (*(volatile t_u32 *)(APBUART0_BASE + 0x00UL))\n" +
		"#define APBUART_STATUS (*(volatile t_u32 *)(APBUART0_BASE + 0x04UL))\n" +
		"#define APBUART_CTRL (*(volatile t_u32 *)(APBUART0_BASE + 0x08UL))\n"
	for _, tc := range []struct {
		name   string
		edit   func(t *testing.T, dir string)
		hits   int
		header string
		line   int
	}{
		{name: "fires_on_fixture", hits: 1, header: "objmac.h", line: 8},
		{name: "kept_names_quiet", edit: func(t *testing.T, dir string) {
			p := filepath.Join(dir, "objmac.c")
			body, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			// The kept names go first in a .c file (the _POSIX_C_SOURCE spot),
			// and the fixture's own macro becomes an enum.
			writeFixtureFile(t, p, kept+string(body))
			h := filepath.Join(dir, "objmac.h")
			hb, err := os.ReadFile(h)
			if err != nil {
				t.Fatal(err)
			}
			writeFixtureFile(t, h, strings.Replace(string(hb), "#define K_SENT 0x1234U", "enum { K_SENT = 0x1234 };", 1))
		}},
		{name: "triage_exempt_slice", edit: func(t *testing.T, dir string) {
			p := filepath.Join(dir, "tartarus.json")
			var m map[string]any
			body, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(body, &m); err != nil {
				t.Fatal(err)
			}
			m["triage"] = "extract_core"
			out, _ := json.MarshalIndent(m, "", "  ")
			writeFixtureFile(t, p, string(out)+"\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			slice := filepath.Join(dir, "slice")
			copyDirForMigrateTest(t, fixture, slice)
			if tc.edit != nil {
				tc.edit(t, slice)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			report, err := docker.RunInSandbox(ctx, image, dir, "verify-fast", "--slice-dir=/workspace/src/slice")
			if err != nil {
				t.Fatal(err)
			}
			ran := false
			for _, g := range report.Gates {
				ran = ran || (g.Name == "L1-tartarus-lint" && g.Status != "skip")
			}
			if !ran {
				t.Fatalf("L1-tartarus-lint did not run: %+v", report.Gates)
			}
			var hits []diag.Diagnostic
			for _, d := range report.Diagnostics {
				if d.RuleID == rule {
					hits = append(hits, d)
				}
			}
			if len(hits) != tc.hits {
				t.Fatalf("%s findings = %d, want %d: %+v", rule, len(hits), tc.hits, hits)
			}
			for _, d := range hits {
				if d.Gate != "L1-tartarus-lint" || d.Severity != "error" {
					t.Errorf("finding gate/severity = %s/%s, want L1-tartarus-lint/error", d.Gate, d.Severity)
				}
				if filepath.Base(d.File) != tc.header || d.Line != tc.line {
					t.Errorf("finding at %s:%d, want %s:%d", d.File, d.Line, tc.header, tc.line)
				}
				if !strings.Contains(d.Message, "K_SENT") {
					t.Errorf("message does not name the macro: %q", d.Message)
				}
			}
			if tc.hits > 0 && report.Status != diag.StatusFail {
				t.Errorf("status = %s, want fail", report.Status)
			}
		})
	}
}
