package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestAuditLocksCLI (CP 8.19): `audit <slice> --locks --json` reports the
// committed core/t_diff with a valid lock and exits 0; --locks refuses to be
// combined with --gcs, --ub or --clean-room (exit 2).
func TestAuditLocksCLI(t *testing.T) {
	slice := filepath.Join("..", "..", "core", "t_diff")
	out, code := captureStdout(t, func() int { return runCLI([]string{"audit", slice, "--locks", "--json"}) })
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var r struct {
		Status string `json:"status"`
		Locks  []struct {
			Slice     string `json:"slice"`
			LockValid bool   `json:"lock_valid"`
		} `json:"locks"`
		Summary struct {
			Deviations   int `json:"deviations"`
			Suppressions int `json:"suppressions"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	if r.Status != "pass" || len(r.Locks) != 1 || r.Locks[0].Slice != "t_diff" || !r.Locks[0].LockValid ||
		r.Summary.Deviations != 0 || r.Summary.Suppressions != 0 {
		t.Fatalf("report = %+v", r)
	}
	for _, extra := range []string{"--gcs", "--ub", "--clean-room"} {
		if _, code := captureStdout(t, func() int { return runCLI([]string{"audit", slice, "--locks", extra}) }); code != 2 {
			t.Errorf("--locks %s: exit %d, want 2", extra, code)
		}
	}
	if _, code := captureStdout(t, func() int { return runCLI([]string{"audit", "--locks"}) }); code != 2 {
		t.Errorf("--locks without a path: exit %d, want 2", code)
	}
}
