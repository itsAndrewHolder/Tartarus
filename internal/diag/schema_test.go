package diag

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// schemaPath is the report schema shared with the C-side runner and the e2e
// tests (schemas/report.v2.json at the repo root).
const schemaPath = "../../schemas/report.v2.json"

// loadReportSchema decodes schemas/report.v2.json into generic JSON values.
func loadReportSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(schemaPath))
	if err != nil {
		t.Fatalf("read schema %s: %v", schemaPath, err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("parse schema %s: %v", schemaPath, err)
	}
	if _, ok := root["$schema"].(string); !ok {
		t.Fatalf("schema %s has no $schema declaration", schemaPath)
	}
	return root
}

// validateReportAgainstSchema marshals rep and validates the resulting document
// against schemas/report.v2.json with the stdlib-only validator below.
func validateReportAgainstSchema(t *testing.T, rep Report) {
	t.Helper()
	root := loadReportSchema(t)
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("re-decode report: %v", err)
	}
	var errs []string
	validateValue(root, root, doc, "report", &errs)
	if len(errs) > 0 {
		t.Fatalf("report does not validate against %s:\n  %s", schemaPath, strings.Join(errs, "\n  "))
	}
}

// TestSchemaEveryRule builds a report with one diagnostic per registered rule,
// normalizes it, and validates it against schemas/report.v2.json.
func TestSchemaEveryRule(t *testing.T) {
	rules := AllRules()
	if len(rules) == 0 {
		t.Fatal("rule registry is empty")
	}

	rep := Report{
		Status: StatusPass,
		Phase:  PhaseVerify,
		Slice:  "schema_fixture",
		Gates: []GateResult{{
			Name:       "L1-tartarus-lint",
			Status:     StatusPass,
			DurationMs: 3,
			Summary:    fmt.Sprintf("%d rules checked", len(rules)),
		}},
		Diagnostics: make([]Diagnostic, 0, len(rules)),
	}
	for i, doc := range rules {
		d := Diagnostic{
			Gate:     "L1-tartarus-lint",
			Tool:     "tartarus-lint",
			RuleID:   doc.ID,
			Severity: "error",
			File:     "schema_fixture.c",
			Line:     i + 1,
			Column:   1,
			Message:  fmt.Sprintf("%s: %s", doc.ID, doc.Summary),
			Hint:     doc.Hint,
		}
		if i == 0 {
			// Exercise the optional $defs the later cards build on.
			d.Related = []Location{{File: "schema_fixture.h", Line: 4, Column: 2, Message: "declared here"}}
			d.Fixes = []Fix{{
				ID:            "fix-1",
				Range:         Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 5},
				Replacement:   "x",
				Applicability: ApplicabilityMachine,
			}}
			d.FaultClass = FaultSignalSegv // a site override survives the fill pass
			d.Provenance = &ProvenanceEntry{
				Lane:             "analysis",
				Toolchain:        "tartarus-lint",
				ToolchainVersion: "0.4.0",
				ToolchainSource:  "pinned_image",
			}
		}
		rep.Diagnostics = append(rep.Diagnostics, d)
	}

	SortAndDedupe(&rep)

	if rep.ReportSchema != ReportSchemaVersion {
		t.Fatalf("report_schema = %d, want %d", rep.ReportSchema, ReportSchemaVersion)
	}
	if got := len(rep.Diagnostics); got != len(rules) {
		t.Fatalf("report has %d diagnostics, want one per registered rule (%d)", got, len(rules))
	}
	for _, d := range rep.Diagnostics {
		if len(d.Fingerprint) != 16 {
			t.Fatalf("rule %s fingerprint %q is not 16 hex characters", d.RuleID, d.Fingerprint)
		}
		if _, err := hex.DecodeString(d.Fingerprint); err != nil {
			t.Fatalf("rule %s fingerprint %q is not hexadecimal: %v", d.RuleID, d.Fingerprint, err)
		}
	}

	for _, d := range rep.Diagnostics {
		if !ValidFaultClass(d.FaultClass) {
			t.Fatalf("rule %s: fill pass left class %q", d.RuleID, d.FaultClass)
		}
	}
	validateReportAgainstSchema(t, rep)
}

// TestSchemaFaultClassRequired (CP 3.6): an error needs a class from the
// closed set; a warning may omit it.
func TestSchemaFaultClassRequired(t *testing.T) {
	root, err := LoadSchemaFile(filepath.Join("..", "..", "schemas", "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc := func(sev, class string) any {
		d := map[string]any{"gate": "g", "tool": "t", "rule_id": "T-L1-X", "severity": sev,
			"message": "m", "fingerprint": "0123456789abcdef", "occurrences": float64(1)}
		if class != "" {
			d["fault_class"] = class
		}
		return map[string]any{"report_schema": float64(ReportSchemaVersion), "status": "fail", "phase": "verify",
			"gates": []any{}, "diagnostics": []any{d}}
	}
	for _, c := range []struct {
		sev, class string
		ok         bool
	}{
		{"error", "static", true},
		{"error", "", false},
		{"error", "correctness", false},
		{"warning", "", true},
	} {
		errs := ValidateJSON(root, doc(c.sev, c.class))
		if (len(errs) == 0) != c.ok {
			t.Errorf("severity %s class %q: valid=%v, want %v (%v)", c.sev, c.class, len(errs) == 0, c.ok, errs)
		}
	}
}

// TestFingerprintStable requires identical input to give an identical value
// across runs and across repeated normalization.
func TestFingerprintStable(t *testing.T) {
	build := func() Report {
		return Report{
			Status: StatusFail,
			Phase:  PhaseVerify,
			Gates:  []GateResult{{Name: "L1-gcc", Status: StatusFail, DurationMs: 12}},
			Diagnostics: []Diagnostic{{
				Gate:     "L1-gcc",
				Tool:     "gcc",
				RuleID:   "T-GCC",
				Severity: "error",
				File:     "slice.c",
				Line:     12,
				Column:   3,
				Message:  "ISO C90 forbids mixed declarations and code",
			}},
		}
	}

	first, second := build(), build()
	SortAndDedupe(&first)
	SortAndDedupe(&second)

	a, b := first.Diagnostics[0].Fingerprint, second.Diagnostics[0].Fingerprint
	if a != b {
		t.Fatalf("fingerprint not stable: %q != %q", a, b)
	}
	if len(a) != 16 {
		t.Fatalf("fingerprint %q length = %d, want 16", a, len(a))
	}
	if _, err := hex.DecodeString(a); err != nil {
		t.Fatalf("fingerprint %q is not hexadecimal: %v", a, err)
	}

	SortAndDedupe(&first)
	if again := first.Diagnostics[0].Fingerprint; again != a {
		t.Fatalf("fingerprint changed on re-normalization: %q != %q", again, a)
	}
}

// TestFingerprintIgnoresLine requires moving a finding (line/column only) to
// keep the fingerprint, while a different rule changes it.
func TestFingerprintIgnoresLine(t *testing.T) {
	fingerprintOf := func(d Diagnostic) string {
		t.Helper()
		rep := Report{
			Status:      StatusFail,
			Phase:       PhaseVerify,
			Gates:       []GateResult{{Name: "L1-tartarus-lint", Status: StatusFail}},
			Diagnostics: []Diagnostic{d},
		}
		SortAndDedupe(&rep)
		if len(rep.Diagnostics) != 1 {
			t.Fatalf("expected 1 diagnostic, got %d", len(rep.Diagnostics))
		}
		return rep.Diagnostics[0].Fingerprint
	}

	base := Diagnostic{
		Gate:     "L1-tartarus-lint",
		Tool:     "tartarus-lint",
		RuleID:   "T-L1-NO-RECURSION",
		Severity: "error",
		File:     "slice.c",
		Line:     10,
		Column:   3,
		Message:  `cannot open "./src/slice.c" at line 10`,
	}
	baseFP := fingerprintOf(base)

	moved := base
	moved.Line = 99
	moved.Column = 42
	if got := fingerprintOf(moved); got != baseFP {
		t.Fatalf("fingerprint changed when only line/column moved: %q != %q", got, baseFP)
	}

	renumbered := base
	renumbered.Message = `cannot open "./src/slice.c" at line 4242`
	if got := fingerprintOf(renumbered); got != baseFP {
		t.Fatalf("fingerprint changed on digit-only message edits: %q != %q", got, baseFP)
	}

	otherPath := base
	otherPath.Message = `cannot open "./src/other_file.c" at line 10`
	if got := fingerprintOf(otherPath); got != baseFP {
		t.Fatalf("fingerprint changed on quoted path edits: %q != %q", got, baseFP)
	}

	sameFile := base
	sameFile.File = "./slice.c"
	if got := fingerprintOf(sameFile); got != baseFP {
		t.Fatalf("fingerprint changed on a leading ./ in file: %q != %q", got, baseFP)
	}

	otherRule := base
	otherRule.RuleID = "T-L1-NO-GOTO"
	if got := fingerprintOf(otherRule); got == baseFP {
		t.Fatalf("different rules share fingerprint %q", got)
	}
}

// TestSchemaRejectsBadReports guards the validator against going vacuous: an
// unknown diagnostic field, a missing fingerprint and a wrong schema version
// must each be rejected.
func TestSchemaRejectsBadReports(t *testing.T) {
	root := loadReportSchema(t)
	good := Report{Status: StatusFail, Phase: PhaseVerify, Diagnostics: []Diagnostic{{
		Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-RECURSION",
		Severity: "error", Message: "Recursion detected",
	}}}
	SortAndDedupe(&good)
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	mutate := map[string]func(m map[string]any){
		"unknown diagnostic field": func(m map[string]any) {
			m["diagnostics"].([]any)[0].(map[string]any)["bogus"] = 1
		},
		"missing fingerprint": func(m map[string]any) {
			delete(m["diagnostics"].([]any)[0].(map[string]any), "fingerprint")
		},
		"wrong schema version": func(m map[string]any) { m["report_schema"] = 1 },
	}
	for name, fn := range mutate {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		fn(doc)
		var errs []string
		validateValue(root, root, doc, "$", &errs)
		if len(errs) == 0 {
			t.Errorf("%s: validator accepted an invalid report", name)
		}
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var errs []string
	validateValue(root, root, doc, "$", &errs)
	if len(errs) != 0 {
		t.Fatalf("valid report rejected: %v", errs)
	}
}

// TestSchemaLockOrder verifies schemas/report.v2.json accepts valid lock_order
// reports and rejects malformed ones (CP 9.2).
func TestSchemaLockOrder(t *testing.T) {
	rep := Report{
		Status: StatusPass,
		Phase:  PhaseVerify,
		Slice:  "lockorder_ok",
		Gates:  []GateResult{{Name: "L1-tartarus-lint", Status: StatusPass}},
		LockOrder: &LockOrderReport{
			Edges: []LockOrderEdge{{
				From: "m1", To: "m2", File: "a.c", Line: 11, Function: "lockorder_ok_step_a",
			}},
			Cycles: []LockOrderCycle{{
				Nodes: []string{"m1", "m2", "m1"},
				Edges: []LockOrderEdge{
					{From: "m1", To: "m2", File: "a.c", Line: 11, Function: "abba_step_a"},
					{From: "m2", To: "m1", File: "b.c", Line: 10, Function: "abba_step_b"},
				},
			}},
			Notes: []string{"edge unresolved:a.c:12:m -> m2 passes through an unresolved mutex identity"},
		},
	}
	SortAndDedupe(&rep)
	validateReportAgainstSchema(t, rep)

	root, err := LoadSchemaFile(filepath.Join("..", "..", "schemas", "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var bad map[string]any
	if err := json.Unmarshal(raw, &bad); err != nil {
		t.Fatal(err)
	}
	bad["lock_order"].(map[string]any)["extra"] = true
	if errs := ValidateJSON(root, bad); len(errs) == 0 {
		t.Fatal("validator accepted unknown lock_order property")
	}
}

// TestSchemaStack verifies schemas/report.v2.json accepts valid stack reports
// and rejects malformed ones (CP 9.10).
func TestSchemaStack(t *testing.T) {
	rep := Report{
		Status: StatusPass,
		Phase:  PhaseVerify,
		Slice:  "stack_ok_freestanding",
		Gates:  []GateResult{{Name: "L1-tartarus-lint", Status: StatusPass}},
		Stack: &StackReport{
			BudgetBytes:       4096,
			CeilingBytes:      4096,
			CallOverheadBytes: 32,
			LaneBounds: []StackLaneBound{
				{Lane: "dos16", StackBytes: 8192, Source: "internal/gates/layer2.go:dos16StackBytes"},
				{Lane: "leon3-bare", StackBytes: 65536, Source: "arch/leon3/leon3.ld:_stack_limit"},
			},
			ByEntry: []StackEntry{{
				Entry:      "stack_ok_run",
				File:       "a.c",
				Line:       10,
				WorstBytes: 3664,
				Path: []StackPathFrame{
					{Function: "stack_ok_run", File: "a.c", Line: 10, FrameBytes: 1800, OverheadBytes: 32},
					{Function: "stack_ok_leaf", File: "b.c", Line: 8, FrameBytes: 1800, OverheadBytes: 32},
				},
			}},
		},
	}
	SortAndDedupe(&rep)
	validateReportAgainstSchema(t, rep)

	root, err := LoadSchemaFile(filepath.Join("..", "..", "schemas", "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var bad map[string]any
	if err := json.Unmarshal(raw, &bad); err != nil {
		t.Fatal(err)
	}
	bad["stack"].(map[string]any)["extra"] = true
	if errs := ValidateJSON(root, bad); len(errs) == 0 {
		t.Fatal("validator accepted unknown stack property")
	}
}

// TestNotRunStandsAtTheTop (CP 9.13i): what a gate could not look at is on the
// screen before the first gate, and in the schema.
func TestNotRunStandsAtTheTop(t *testing.T) {
	rep := Report{
		Status: StatusPass, Phase: PhaseVerify, Slice: "s",
		Gates:  []GateResult{{Name: "L2-dos", Status: StatusSkipped, Summary: "skipped (no dos variant)"}, {Name: "L4-musl", Status: StatusPass}},
		NotRun: []NotRun{{Gate: "L2-dos", Reason: "skipped (no dos variant)"}},
	}
	SortAndDedupe(&rep)
	validateReportAgainstSchema(t, rep)
	text := rep.FormatHuman()
	at, gates := strings.Index(text, "NOT RUN: L2-dos: skipped (no dos variant)"), strings.Index(text, "  - ")
	if at < 0 || gates < at {
		t.Errorf("the gate that did not run is not above the gates:\n%s", text)
	}
	if rep.NotRun = nil; strings.Contains(rep.FormatHuman(), "NOT RUN") {
		t.Error("a report in which every gate ran says that one did not")
	}
}
