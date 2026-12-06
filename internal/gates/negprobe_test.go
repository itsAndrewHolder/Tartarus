package gates

import (
	"context"
	"sort"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestNegProbeGatesMatchProfiles: the gates a manifest may name in
// negative_probes are exactly the native L4 profiles (plus L4-tsan, added for
// concurrent slices), so a probe can never name a gate that does not run.
func TestNegProbeGatesMatchProfiles(t *testing.T) {
	var want []string
	for _, p := range layer4Profiles() {
		want = append(want, p.Gate)
	}
	want = append(want, "L4-tsan")
	got := append([]string{}, contract.NegativeProbeGates...)
	sort.Strings(want)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("NegativeProbeGates = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("NegativeProbeGates = %v, want %v", got, want)
		}
	}
}

// TestNegProbeCannotRunFails: a probe whose gate is not built, or that the
// tier matrix skips, fails verify with T-L4-NEGPROBE-SKIPPED instead of
// passing quietly.
func TestNegProbeCannotRunFails(t *testing.T) {
	m := &contract.Manifest{
		SchemaVersion: contract.ManifestSchemaV2,
		Compliance:    "c17_strict",
		NegativeProbes: []contract.NegativeProbe{
			{ID: "missing", File: "p1.c", Gate: "L4-asan-ubsan", ExpectFaultClass: diag.FaultSanitizer},
			{ID: "tier-skip", File: "p2.c", Gate: "L4-gcc-O2", ExpectFaultClass: diag.FaultSanitizer},
		},
	}
	if Classify("L4-gcc-O2", "c17_strict").Mode != ModeSkip {
		t.Skip("tier matrix no longer skips L4-gcc-O2 for c17_strict; pick another skipped gate")
	}
	profiles := []buildProfile{{Gate: "L4-gcc-O2"}}
	out := runNegativeProbes(context.Background(), t.TempDir(), t.TempDir(), nil, nil, profiles, m)
	if out.Gate.Status != diag.StatusFail {
		t.Fatalf("gate status = %s, want fail", out.Gate.Status)
	}
	if len(out.Diags) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", out.Diags)
	}
	for _, d := range out.Diags {
		if d.RuleID != "T-L4-NEGPROBE-SKIPPED" || d.Severity != "error" {
			t.Fatalf("want T-L4-NEGPROBE-SKIPPED error, got %+v", d)
		}
	}
	for _, r := range out.Gate.NegativeProbes {
		if r.Outcome != diag.ProbeSkipped {
			t.Fatalf("want skipped outcome, got %+v", r)
		}
	}
}
