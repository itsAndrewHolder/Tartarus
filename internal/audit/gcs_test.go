package audit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// synthetic returns a small table, coverage and Tier 0 map that exercise
// every GCS status (ids are real guideline numbers; no MISRA text).
func synthetic(t *testing.T) Inputs {
	t.Helper()
	tbl, err := misra.Parse([]byte(`{"standard":"MISRA C:2025","guidelines":[
 {"id":"Dir 4.1","kind":"directive","category":"required","applies_to":{"c90":true}},
 {"id":"Rule 17.2","kind":"rule","category":"required","applies_to":{"c90":true}},
 {"id":"Rule 15.5","kind":"rule","category":"advisory","applies_to":{"c90":true}},
 {"id":"Rule 17.7","kind":"rule","category":"required","applies_to":{"c90":true}},
 {"id":"Rule 21.6","kind":"rule","category":"required","applies_to":{"c90":true}},
 {"id":"Rule 22.1","kind":"rule","category":"required","applies_to":{"c90":true}},
 {"id":"Rule 1.3","kind":"rule","category":"required","applies_to":{"c90":true}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	cov := &misra.Coverage{Rows: []misra.CoverageRow{
		{ID: "Dir 4.1", Status: "partial", EvidenceKind: []string{"dynamic"}, EnforcingRuleIDs: []string{"T-L4-ASAN-UBSAN"}},
		{ID: "Rule 17.2", Status: "enforced", EvidenceKind: []string{"static-decidable"}, EnforcingRuleIDs: []string{"T-L1-NO-RECURSION", "T-MISRA-17.2"}, Fixture: "testdata/negative/03_recursion"},
		{ID: "Rule 15.5", Status: "unenforced", EvidenceKind: []string{"review"}},
		{ID: "Rule 17.7", Status: "partial", EvidenceKind: []string{"static-decidable"}, EnforcingRuleIDs: []string{"T-MISRA-17.7"}},
		{ID: "Rule 21.6", Status: "partial", EvidenceKind: []string{"static-decidable"}, EnforcingRuleIDs: []string{"T-MISRA-21.6"}},
		{ID: "Rule 22.1", Status: "unenforced", EvidenceKind: []string{"review"}, OwnerCheckpoint: "8.21"},
		{ID: "Rule 1.3", Status: "enforced", EvidenceKind: []string{"dynamic"}, EnforcingRuleIDs: []string{"T-L4-ASAN-UBSAN"}},
	}}
	tier0 := map[string]misra.Resolved{
		"Dir 4.1":   {Original: "required", Tier0: "mandatory"},
		"Rule 17.2": {Original: "required", Tier0: "mandatory"},
		"Rule 15.5": {Original: "disapplied", Tier0: "disapplied"},
		"Rule 17.7": {Original: "required", Tier0: "mandatory"},
		"Rule 21.6": {Original: "required", Tier0: "mandatory"},
		"Rule 22.1": {Original: "required", Tier0: "mandatory"},
		"Rule 1.3":  {Original: "required", Tier0: "mandatory"},
	}
	rep := &diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass}, {Name: "L1-tartarus-lint", Status: diag.StatusPass},
			{Name: "L1-cppcheck-misra", Status: diag.StatusFail},
		},
		Diagnostics: []diag.Diagnostic{{Gate: "L1-cppcheck-misra", RuleID: "T-MISRA-17.7", File: "rb.c", Line: 12, Severity: "error"}},
	}
	own := []misra.OwnFinding{{Guideline: "Rule 21.6", File: "include/tartarus_runtime.c", Line: 2, OwnerCheckpoint: "3.5"}}
	dirs, err := misra.LoadDirectives()
	if err != nil {
		t.Fatal(err)
	}
	return Inputs{Slice: "synthetic", ReportFrom: "fabricated report", Table: tbl, Coverage: cov, Tier0: tier0, Own: own, Report: rep, Directives: dirs}
}

// TestGCSGolden (CP 2.13) pins the JSON of a synthetic slice covering every
// status. Regenerate with TARTARUS_UPDATE_GOLDEN=1.
func TestGCSGolden(t *testing.T) {
	g := Build(synthetic(t))
	got, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	golden := filepath.Join("testdata", "gcs_golden.json")
	if os.Getenv("TARTARUS_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("GCS JSON differs from %s:\n%s", golden, got)
	}
	wantStatus := map[string]string{
		"Dir 4.1": StatusEvidenceMissing, "Rule 17.2": StatusCompliant, "Rule 15.5": StatusDisapplied,
		"Rule 17.7": StatusFinding, "Rule 21.6": StatusFinding, "Rule 22.1": StatusUnenforced,
		"Rule 1.3": StatusUnenforced, // enforced by L4-asan-ubsan, which a fast report never ran
	}
	// A passing L1 gate other than the enforcing one is no evidence: drop
	// L1-tartarus-lint and Rule 17.2 (T-L1-NO-RECURSION) is not compliant.
	in := synthetic(t)
	in.Report.Gates = in.Report.Gates[:1]
	for _, r := range Build(in).Rows {
		if r.ID == "Rule 17.2" && r.Status == StatusCompliant {
			t.Error("Rule 17.2 compliant without L1-tartarus-lint evidence")
		}
	}
	// A tool error is missing evidence, never a finding.
	in = synthetic(t)
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: "L1-cppcheck-misra", RuleID: "T-CPPCHECK-ERROR"}}
	for _, r := range Build(in).Rows {
		if r.Status == StatusFinding && r.ID != "Rule 21.6" {
			t.Errorf("%s: tool error counted as a finding", r.ID)
		}
	}
	total := 0
	for _, r := range g.Rows {
		if r.Status != wantStatus[r.ID] {
			t.Errorf("%s: status %s, want %s", r.ID, r.Status, wantStatus[r.ID])
		}
		if r.Status != StatusCompliant && r.OwnerCheckpoint == "" && len(r.Evidence) == 0 {
			t.Errorf("%s: not compliant but has neither owner nor evidence", r.ID)
		}
	}
	for _, n := range g.Summary {
		total += n
	}
	if total != len(g.Rows) || g.ExitCode(false) != 0 || g.ExitCode(true) != 1 {
		t.Errorf("summary total %d of %d rows; exit %d/%d", total, len(g.Rows), g.ExitCode(false), g.ExitCode(true))
	}
}

// TestGCSDeviationFails (CP 2.13, Q39): a deviation (fixture 77's
// deviations/ directory) or an unrecorded suppression fails the default run.
func TestGCSDeviationFails(t *testing.T) {
	_, err := contract.LoadManifest(filepath.Join("..", "..", "testdata", "negative", "77_deviation_dir"))
	if err == nil || contract.ManifestRuleID(err) != "T-L0-DEVIATION-FORBIDDEN" {
		t.Fatalf("fixture 77 must be refused as a deviation, got %v", err)
	}
	in := synthetic(t)
	in.Report, in.Deviation = nil, err.Error()
	if g := Build(in); g.ExitCode(false) != 1 {
		t.Fatal("a deviation must make audit --gcs exit non-zero")
	}
	in = synthetic(t)
	in.Report.Diagnostics = append(in.Report.Diagnostics, diag.Diagnostic{Gate: "L1-no-suppress", RuleID: "T-L1-SUPPRESSION", File: "rb.c", Line: 4})
	if g := Build(in); g.Suppressions != 1 || g.ExitCode(false) != 1 {
		t.Fatal("an unrecorded suppression must make audit --gcs exit non-zero")
	}
}

// TestGCSStrictPassesWhenAllCompliant (CP 2.13): --strict fails on the real
// tables today (many unenforced) and passes on a fabricated all-compliant
// table.
func TestGCSStrictPassesWhenAllCompliant(t *testing.T) {
	in := synthetic(t)
	in.Own = nil
	in.Report.Diagnostics = nil
	in.Report.Gates = []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass}, {Name: "L1-tartarus-lint", Status: diag.StatusPass}}
	for i := range in.Coverage.Rows {
		if in.Coverage.Rows[i].ID != "Rule 15.5" {
			in.Coverage.Rows[i].Status = misra.StatusEnforced
			in.Coverage.Rows[i].EnforcingRuleIDs = []string{"T-L1-NO-RECURSION"}
		}
	}
	in.Table, _ = misra.Parse([]byte(`{"guidelines":[]}`)) // all rules, no directives
	g := Build(in)
	if g.ExitCode(true) != 0 || g.Summary[StatusCompliant] != len(g.Rows)-1 || g.Summary[StatusDisapplied] != 1 {
		t.Fatalf("all-compliant table must pass --strict: %+v", g.Summary)
	}

	real := Inputs{Report: &diag.Report{}}
	var err error
	if real.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if real.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if real.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	rg := Build(real)
	for _, r := range rg.Rows {
		if r.Status != StatusCompliant && r.OwnerCheckpoint == "" && len(r.Evidence) == 0 {
			t.Errorf("real table %s: not compliant but has neither owner nor evidence", r.ID)
		}
		if r.Status == StatusCompliant {
			t.Errorf("real table %s: compliant with an empty report (no gate evidence)", r.ID)
		}
	}
	if len(rg.Rows) != 173 || rg.ExitCode(false) != 0 || rg.ExitCode(true) != 1 {
		t.Fatalf("real tables: %d rows, exit %d/%d (want 173, 0, 1)", len(rg.Rows), rg.ExitCode(false), rg.ExitCode(true))
	}
	for _, r := range rg.Rows {
		if strings.HasPrefix(r.ID, "Rule 22.1") && r.ID != "Rule 22.1" && r.ID != "Rule 22.10" {
			t.Errorf("C90 GCS must exclude C11-only guideline %s", r.ID)
		}
	}
}

// TestGateForC23Forward (CP 2.15a): T-C23-FORWARD is credited to its own
// gate, not to L1-gcc through the T-GCC- prefix.
func TestGateForC23Forward(t *testing.T) {
	if g := gateFor("T-C23-FORWARD"); g != "L1-c23-forward" {
		t.Fatalf("gateFor(T-C23-FORWARD) = %q", g)
	}
}

// TestGCSDisappliedReplacedBy (CP 8.6): Rule 19.2 reports disapplied-by-GRP
// with replacement rule T-L1-TAGGED-UNION in both JSON and text output.
func TestGCSDisappliedReplacedBy(t *testing.T) {
	tb, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	cov, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	tier0, err := misra.Tier0()
	if err != nil {
		t.Fatal(err)
	}
	g := Build(Inputs{Slice: "examples/ringbuf", Table: tb, Coverage: cov, Tier0: tier0, Report: &diag.Report{}})
	var found *Row
	for i := range g.Rows {
		if g.Rows[i].ID == "Rule 19.2" {
			found = &g.Rows[i]
			break
		}
	}
	if found == nil {
		t.Fatal("Rule 19.2 row missing from GCS")
	}
	if found.Status != StatusDisapplied || found.ReplacedBy != "T-L1-TAGGED-UNION" {
		t.Fatalf("Rule 19.2 row = %+v, want status=%q replaced_by=T-L1-TAGGED-UNION", *found, StatusDisapplied)
	}
	if len(found.Evidence) != 1 || found.Evidence[0] != "GRP: Disapplied (replaced by T-L1-TAGGED-UNION)" {
		t.Fatalf("Rule 19.2 evidence = %v", found.Evidence)
	}
	var buf strings.Builder
	g.WriteText(&buf)
	matchedLine := false
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(line, "Rule 19.2") {
			if !strings.Contains(line, StatusDisapplied) || !strings.Contains(line, "(replaced by T-L1-TAGGED-UNION)") {
				t.Fatalf("Rule 19.2 text line missing disapplied replacement: %q", line)
			}
			matchedLine = true
			break
		}
	}
	if !matchedLine {
		t.Fatalf("WriteText missing Rule 19.2 row:\n%s", buf.String())
	}
}

func TestGCSIdentifierCoverage(t *testing.T) {
	in := Inputs{Report: &diag.Report{}}
	var err error
	if in.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if in.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	if in.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if in.Directives, err = misra.LoadDirectives(); err != nil {
		t.Fatal(err)
	}
	check := func(status string) {
		t.Helper()
		r := reviewTestRow(t, Build(in), "Dir 4.5")
		if r.Status != status || r.OwnerCheckpoint != "8.12" || !strings.Contains(strings.Join(r.Evidence, " "), "enforced by T-M25-D4-5") {
			t.Fatalf("want %s with Dir 4.5 coverage and owner, got %+v", status, r)
		}
	}
	check(StatusUnenforced)
	in.Report.Gates = []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusPass}}
	check(StatusCompliant)
	in.Report.Gates[0].Status = diag.StatusFail
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: "L1-tartarus-lint", RuleID: "T-M25-D4-5", File: "names.c", Line: 3}}
	check(StatusFinding)
}

// TestGCSSizedTypedefCoverage (CP 8.13): Dir 4.6 is enforced by T-M25-D4-6,
// owner 8.13, and reads unenforced, compliant or finding by the L1 result.
func TestGCSSizedTypedefCoverage(t *testing.T) {
	in := Inputs{Report: &diag.Report{}}
	var err error
	if in.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if in.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	if in.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if in.Directives, err = misra.LoadDirectives(); err != nil {
		t.Fatal(err)
	}
	check := func(status string) {
		t.Helper()
		r := reviewTestRow(t, Build(in), "Dir 4.6")
		if r.Status != status || r.OwnerCheckpoint != "8.13" || !strings.Contains(strings.Join(r.Evidence, " "), "enforced by T-M25-D4-6") {
			t.Fatalf("want %s with Dir 4.6 coverage and owner, got %+v", status, r)
		}
	}
	check(StatusUnenforced)
	in.Report.Gates = []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusPass}}
	check(StatusCompliant)
	in.Report.Gates[0].Status = diag.StatusFail
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: "L1-tartarus-lint", RuleID: "T-M25-D4-6", File: "count.c", Line: 4}}
	check(StatusFinding)
}

// TestGCSStructHidingCoverage (CP 8.14): Dir 4.8 is enforced by T-M25-D4-8,
// owner 8.14, and reads unenforced, compliant or finding by the L1 result.
func TestGCSStructHidingCoverage(t *testing.T) {
	in := Inputs{Report: &diag.Report{}}
	var err error
	if in.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if in.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	if in.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if in.Directives, err = misra.LoadDirectives(); err != nil {
		t.Fatal(err)
	}
	check := func(status string) {
		t.Helper()
		r := reviewTestRow(t, Build(in), "Dir 4.8")
		if r.Status != status || r.OwnerCheckpoint != "8.14" || !strings.Contains(strings.Join(r.Evidence, " "), "enforced by T-M25-D4-8") {
			t.Fatalf("want %s with Dir 4.8 coverage and owner, got %+v", status, r)
		}
	}
	check(StatusUnenforced)
	in.Report.Gates = []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusPass}}
	check(StatusCompliant)
	in.Report.Gates[0].Status = diag.StatusFail
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: "L1-tartarus-lint", RuleID: "T-M25-D4-8", File: "use.c", Line: 4}}
	check(StatusFinding)
}

// TestGCSFnMacroCoverage (CP 8.15): Dir 4.9 is enforced by T-L1-NO-FN-MACRO,
// owner 8.15, and reads unenforced, compliant or finding by the L1 result.
func TestGCSFnMacroCoverage(t *testing.T) {
	in := Inputs{Report: &diag.Report{}}
	var err error
	if in.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if in.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	if in.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if in.Directives, err = misra.LoadDirectives(); err != nil {
		t.Fatal(err)
	}
	check := func(status string) {
		t.Helper()
		r := reviewTestRow(t, Build(in), "Dir 4.9")
		if r.Status != status || r.OwnerCheckpoint != "8.15" || !strings.Contains(strings.Join(r.Evidence, " "), "enforced by T-L1-NO-FN-MACRO") {
			t.Fatalf("want %s with Dir 4.9 coverage and owner, got %+v", status, r)
		}
	}
	check(StatusUnenforced)
	in.Report.Gates = []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusPass}}
	check(StatusCompliant)
	in.Report.Gates[0].Status = diag.StatusFail
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: "L1-tartarus-lint", RuleID: "T-L1-NO-FN-MACRO", File: "macro.c", Line: 4}}
	check(StatusFinding)
}

func TestGCSThreadCreate(t *testing.T) {
	in := Inputs{Slice: "unrelated", Compliance: "portable", Report: &diag.Report{}}
	var err error
	if in.Table, err = misra.Load(); err != nil {
		t.Fatal(err)
	}
	if in.Coverage, err = misra.LoadCoverage(); err != nil {
		t.Fatal(err)
	}
	if in.Tier0, err = misra.Tier0(); err != nil {
		t.Fatal(err)
	}
	if in.Directives, err = misra.LoadDirectives(); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		g := Build(in)
		total := 0
		for _, n := range g.Summary {
			total += n
		}
		if len(g.Rows) != 173 || total != 173 || len(g.SupplementalDirectives) != 1 {
			t.Fatalf("rows=%d total=%d supplements=%+v", len(g.Rows), total, g.SupplementalDirectives)
		}
		for _, r := range g.Rows {
			if r.ID == "Dir 5.3" {
				t.Fatal("Dir 5.3 leaked into C90 rows")
			}
		}
		r := g.SupplementalDirectives[0]
		if r.ID != "Dir 5.3" || r.Kind != "directive" ||
			r.OriginalCategory != "required" || r.Tier0Category != "" ||
			r.CoverageStatus != misra.StatusEnforced ||
			r.Status != want || r.OwnerCheckpoint != "9.13" ||
			!strings.Contains(strings.Join(r.Evidence, " "), "enforced by T-L1-THREAD-CREATE") {
			t.Fatalf("want %s, got %+v", want, r)
		}
		var b strings.Builder
		g.WriteText(&b)
		if !strings.Contains(b.String(), "Dir 5.3") {
			t.Fatal("supplement omitted from text")
		}
	}
	check(StatusUnenforced)
	const gate = "L1-tartarus-lint"
	in.Report.Gates = []diag.GateResult{{Name: gate, Status: diag.StatusPass}}
	check(StatusCompliant)
	in.Report.Gates[0].Status = diag.StatusFail
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: gate, RuleID: "T-L1-THREAD-CREATE", Severity: "error"}}
	check(StatusFinding)
	in.Report.Diagnostics[0].RuleID = "T-LINT-ERROR"
	check(StatusUnenforced)
	in.ForeignExempt = true
	in.Report.Diagnostics = []diag.Diagnostic{{Gate: gate, RuleID: "T-L1-THREAD-CREATE", Severity: "info"}}
	if len(Build(in).SupplementalDirectives) != 0 {
		t.Fatal("exempt profile acquired supplemental enforcement")
	}
}
