package gates

import (
	"context"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// stubProbe replaces the version probe with a counting fake.
func stubProbe(t *testing.T) map[string]int {
	t.Helper()
	calls := make(map[string]int)
	old := probeVersion
	probeVersion = func(_ context.Context, tool string) string {
		calls[tool]++
		return tool + " fake 1.0"
	}
	t.Cleanup(func() { probeVersion = old })
	return calls
}

// TestStampProvenanceEveryGateHasProvenance: no gate in the catalogue is left
// without a lane entry, and a skipped gate still names its lane and source.
func TestStampProvenanceEveryGateHasProvenance(t *testing.T) {
	calls := stubProbe(t)
	_ = calls

	results := make([]diag.GateResult, 0, len(AllGateNames()))
	for _, name := range AllGateNames() {
		results = append(results, diag.GateResult{Name: name, Status: diag.StatusPass, Summary: "ok"})
	}
	results = append(results, diag.GateResult{Name: "L5-cbmc", Status: diag.StatusSkipped, Summary: "skipped"})

	stampProvenance(context.Background(), results, false)

	for _, g := range results {
		if len(g.Provenance) == 0 {
			t.Errorf("gate %s has no provenance entry (lanes.ForGate returned none)", g.Name)
		}
		for _, e := range g.Provenance {
			if e.Lane == "" || e.ToolchainSource == "" {
				t.Errorf("gate %s entry %+v lacks lane or toolchain_source", g.Name, e)
			}
		}
	}
}

// TestStampProvenanceSkippedHasNoVersion: a skipped gate gets lane + source but
// no version probe, because nothing ran.
func TestStampProvenanceSkippedHasNoVersion(t *testing.T) {
	calls := stubProbe(t)
	results := []diag.GateResult{{Name: "L4-msan", Status: diag.StatusSkipped, Summary: "skipped"}}
	stampProvenance(context.Background(), results, false)
	if len(results[0].Provenance) == 0 {
		t.Fatal("skipped gate lost its provenance")
	}
	for _, e := range results[0].Provenance {
		if e.ToolchainVersion != "" || e.EmulatorVersion != "" {
			t.Errorf("skipped gate probed a version: %+v", e)
		}
	}
	if len(calls) != 0 {
		t.Errorf("skipped gate probed tools: %v", calls)
	}
}

// TestStampProvenanceWinLLP64TwoSources (CP 3.3): with the MS SDK present L4-win-llp64 gets
// two entries whose toolchain sources differ, and the user_supplied one is
// never merged into the pinned one.
func TestStampProvenanceWinLLP64TwoSources(t *testing.T) {
	stubProbe(t)
	results := []diag.GateResult{{Name: "L4-win-llp64", Status: diag.StatusPass}}
	stampProvenance(context.Background(), results, true)
	if len(results[0].Provenance) != 2 {
		t.Fatalf("L4-win-llp64 with SDK: %d entries, want 2: %+v", len(results[0].Provenance), results[0].Provenance)
	}
	a, b := results[0].Provenance[0], results[0].Provenance[1]
	if a.ToolchainSource == b.ToolchainSource {
		t.Errorf("both entries share source %q: %+v", a.ToolchainSource, results[0].Provenance)
	}
	sawUser := false
	for _, e := range results[0].Provenance {
		if e.ToolchainSource == lanes.SourceUserSupplied {
			sawUser = true
		}
	}
	if !sawUser {
		t.Errorf("no user_supplied entry with the SDK present: %+v", results[0].Provenance)
	}
}

// TestStampProvenanceProbesOncePerTool: many results sharing a toolchain probe
// that toolchain a single time.
func TestStampProvenanceProbesOncePerTool(t *testing.T) {
	calls := stubProbe(t)
	results := make([]diag.GateResult, 0, len(AllGateNames()))
	for _, name := range AllGateNames() {
		results = append(results, diag.GateResult{Name: name, Status: diag.StatusPass})
	}
	stampProvenance(context.Background(), results, false)
	for tool, n := range calls {
		if n != 1 {
			t.Errorf("probe %q called %d times, want 1", tool, n)
		}
	}
	if len(calls) == 0 {
		t.Fatal("provenance stamped without probing any tool")
	}
}
