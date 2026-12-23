package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Row 11 of docs/v0.4.0/research/guard-holes-2026-12-22.md (CP 9.13h): a report
// that was cut does not hold every finding, so it proves no guideline.
func TestAuditRefusesTruncatedReport(t *testing.T) {
	for cut, want := range map[string]int{"true": 2, "false": 0} {
		p := filepath.Join(t.TempDir(), "r.json")
		body := `{"status":"fail","slice":"t_ring","gates":[],"diagnostics":[],` +
			`"summary":{"by_rule":{},"by_gate":{},"total":60,"shown":50,"truncated":` + cut + `}}`
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, rc := captureStdout(t, func() int {
			return runCLI([]string{"audit", filepath.Join("..", "..", "core", "t_ring"), "--gcs", "--report", p})
		})
		if rc != want {
			t.Errorf("truncated %s: exit %d, want %d", cut, rc, want)
		}
	}
}
