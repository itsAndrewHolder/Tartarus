package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func writeLockOrderFile(t *testing.T, dir, name string, doc tuLockOrderFile) {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestLockOrderMergeABBATwoTUs(t *testing.T) {
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{
		TU: "a.c",
		Edges: []diag.LockOrderEdge{{
			From: "m1", To: "m2", File: "a.c", Line: 11, Function: "abba_step_a",
		}},
	})
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{
		TU: "b.c",
		Edges: []diag.LockOrderEdge{{
			From: "m2", To: "m1", File: "b.c", Line: 10, Function: "abba_step_b",
		}},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if rep == nil || len(rep.Edges) != 2 {
		t.Fatalf("expected 2 merged edges, got %+v", rep)
	}
	if len(rep.Cycles) != 1 {
		t.Fatalf("expected 1 cycle, got %+v", rep.Cycles)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %+v", diags)
	}
	d := diags[0]
	if d.RuleID != "T-L1-LOCK-ORDER" || d.Gate != "L1-tartarus-lint" || d.Severity != "error" {
		t.Fatalf("unexpected diagnostic header: %+v", d)
	}
	for _, want := range []string{"m1 -> m2 -> m1", "a.c:11", "b.c:10", "abba_step_a", "abba_step_b"} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("message %q missing %q", d.Message, want)
		}
	}
	if len(d.Related) != 2 {
		t.Fatalf("expected 2 related acquisition sites, got %+v", d.Related)
	}
}

func TestLockOrderMergeThreeTUCycle(t *testing.T) {
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{
		TU:    "a.c",
		Edges: []diag.LockOrderEdge{{From: "m1", To: "m2", File: "a.c", Line: 12, Function: "fa"}},
	})
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{
		TU:    "b.c",
		Edges: []diag.LockOrderEdge{{From: "m2", To: "m3", File: "b.c", Line: 14, Function: "fb"}},
	})
	writeLockOrderFile(t, dir, "lockorder.c.c.json", tuLockOrderFile{
		TU:    "c.c",
		Edges: []diag.LockOrderEdge{{From: "m3", To: "m1", File: "c.c", Line: 16, Function: "fc"}},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 1 || len(rep.Cycles) != 1 {
		t.Fatalf("expected 1 3-TU cycle, got diags=%+v cycles=%+v", diags, rep.Cycles)
	}
	for _, want := range []string{"a.c:12", "b.c:14", "c.c:16"} {
		if !strings.Contains(diags[0].Message, want) {
			t.Errorf("message %q missing %q", diags[0].Message, want)
		}
	}
}

func TestLockOrderMergeConsistentAndReverseAlpha(t *testing.T) {
	// Reverse alphabetical order (z_lock -> a_lock) across two TUs must NOT fail:
	// we must never assume a rank from identifier names or file order.
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{
		TU:    "b.c",
		Edges: []diag.LockOrderEdge{{From: "z_lock", To: "a_lock", File: "b.c", Line: 8, Function: "fb"}},
	})
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{
		TU:    "a.c",
		Edges: []diag.LockOrderEdge{{From: "z_lock", To: "a_lock", File: "a.c", Line: 9, Function: "fa"}},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected 0 diagnostics for consistent reverse-alpha order, got %+v", diags)
	}
	if len(rep.Edges) != 2 || len(rep.Cycles) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestLockOrderMergeSingleTUCycleNotDuplicated(t *testing.T) {
	// A cycle contained solely inside one TU is owned by T-L1-CONCURRENT-LOCK;
	// runLockOrderMerge preserves the edges in the report without adding a second
	// T-L1-LOCK-ORDER diagnostic.
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.solo.c.json", tuLockOrderFile{
		TU: "solo.c",
		Edges: []diag.LockOrderEdge{
			{From: "m1", To: "m2", File: "solo.c", Line: 10, Function: "f1"},
			{From: "m2", To: "m1", File: "solo.c", Line: 20, Function: "f2"},
		},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected no T-L1-LOCK-ORDER for single-TU cycle, got %+v", diags)
	}
	if len(rep.Edges) != 2 {
		t.Fatalf("expected 2 edges preserved in report, got %+v", rep.Edges)
	}
}

func TestLockOrderMergeStructFieldsAndUnresolvedNote(t *testing.T) {
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{
		TU: "a.c",
		Edges: []diag.LockOrderEdge{
			{From: "Pair::m1", To: "Pair::m2", File: "a.c", Line: 15, Function: "fa"},
			{From: "unresolved:a.c:22:p", To: "Pair::m2", File: "a.c", Line: 22, Function: "helper", Unresolved: true},
		},
	})
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{
		TU: "b.c",
		Edges: []diag.LockOrderEdge{
			{From: "Pair::m2", To: "Pair::m1", File: "b.c", Line: 18, Function: "fb"},
		},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 1 || diags[0].RuleID != "T-L1-LOCK-ORDER" {
		t.Fatalf("expected 1 T-L1-LOCK-ORDER for Type::field cycle, got %+v", diags)
	}
	if len(rep.Edges) != 3 {
		t.Fatalf("unresolved edge must not be dropped; got %d edges: %+v", len(rep.Edges), rep.Edges)
	}
	if len(rep.Notes) == 0 || !strings.Contains(rep.Notes[0], "unresolved:a.c:22:p") {
		t.Fatalf("expected unresolved identity note in report, got %+v", rep.Notes)
	}
}

func TestLockOrderMergeDeterministicAndTwoCycles(t *testing.T) {
	build := func(order bool) (*diag.LockOrderReport, []diag.Diagnostic) {
		dir := t.TempDir()
		eA := []diag.LockOrderEdge{
			{From: "a1", To: "a2", File: "a.c", Line: 10, Function: "fa1"},
			{From: "x1", To: "x2", File: "a.c", Line: 30, Function: "fa2"},
		}
		eB := []diag.LockOrderEdge{
			{From: "a2", To: "a1", File: "b.c", Line: 12, Function: "fb1"},
			{From: "x2", To: "x1", File: "b.c", Line: 32, Function: "fb2"},
		}
		if !order {
			eA[0], eA[1] = eA[1], eA[0]
			eB[0], eB[1] = eB[1], eB[0]
		}
		writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{TU: "a.c", Edges: eA})
		writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{TU: "b.c", Edges: eB})
		rep, diags, err := runLockOrderMerge(dir)
		if err != nil {
			t.Fatalf("runLockOrderMerge error: %v", err)
		}
		return rep, diags
	}

	r1, d1 := build(true)
	r2, d2 := build(false)
	if len(d1) != 2 {
		t.Fatalf("expected 2 independent cross-TU cycles, got %d: %+v", len(d1), d1)
	}
	if !reflect.DeepEqual(r1, r2) || !reflect.DeepEqual(d1, d2) {
		t.Fatalf("non-deterministic merge output:\n1: %+v / %+v\n2: %+v / %+v", r1, d1, r2, d2)
	}
}

func TestLockOrderMergeMalformedJSONFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lockorder.bad.c.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runLockOrderMerge(dir); err == nil {
		t.Fatal("expected error on malformed lockorder JSON")
	}
}

func TestLockOrderMergeSimpleCycleNoRevisitTarget(t *testing.T) {
	// a.c has a single-TU cycle m1->m2->m1; b.c adds m1->m3 and m3->m1.
	// Reported cross-TU cycle must be a simple cycle (never repeating m1 in the middle).
	dir := t.TempDir()
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{
		TU: "a.c",
		Edges: []diag.LockOrderEdge{
			{From: "m1", To: "m2", File: "a.c", Line: 10, Function: "fa1"},
			{From: "m2", To: "m1", File: "a.c", Line: 20, Function: "fa2"},
			{From: "m2", To: "m3", File: "a.c", Line: 30, Function: "fa3"},
		},
	})
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{
		TU: "b.c",
		Edges: []diag.LockOrderEdge{
			{From: "m3", To: "m1", File: "b.c", Line: 12, Function: "fb1"},
		},
	})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 1 || len(rep.Cycles) != 1 {
		t.Fatalf("expected 1 cross-TU cycle, got diags=%+v cycles=%+v", diags, rep.Cycles)
	}
	nodes := rep.Cycles[0].Nodes
	// Only the closing node equals the start node; no interior node repeats.
	seen := make(map[string]bool)
	for i := 0; i < len(nodes)-1; i++ {
		if seen[nodes[i]] {
			t.Fatalf("non-simple cycle reported: %v", nodes)
		}
		seen[nodes[i]] = true
	}
	if nodes[0] != nodes[len(nodes)-1] {
		t.Fatalf("cycle does not close: %v", nodes)
	}
}

func TestLockOrderMergeSharedHeaderNotCrossTU(t *testing.T) {
	// Identical edges coming from the same shared header included by two TUs
	// are a single-file cycle (already caught by T-L1-CONCURRENT-LOCK), not cross-TU.
	dir := t.TempDir()
	shared := []diag.LockOrderEdge{
		{From: "m1", To: "m2", File: "shared.h", Line: 8, Function: "h1"},
		{From: "m2", To: "m1", File: "shared.h", Line: 16, Function: "h2"},
	}
	writeLockOrderFile(t, dir, "lockorder.a.c.json", tuLockOrderFile{TU: "a.c", Edges: shared})
	writeLockOrderFile(t, dir, "lockorder.b.c.json", tuLockOrderFile{TU: "b.c", Edges: shared})

	rep, diags, err := runLockOrderMerge(dir)
	if err != nil {
		t.Fatalf("runLockOrderMerge error: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected 0 T-L1-LOCK-ORDER for shared-header single-file cycle, got %+v", diags)
	}
	if len(rep.Edges) != 2 {
		t.Fatalf("expected deduplicated 2 edges, got %d: %+v", len(rep.Edges), rep.Edges)
	}
}
