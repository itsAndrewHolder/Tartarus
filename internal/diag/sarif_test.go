package diag

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// decodeSARIF unmarshals SARIF output into generic JSON maps, which is how
// CP 1.4 validates structure (no third-party SARIF types in tests).
func decodeSARIF(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("SARIF output is not valid JSON: %v\n%s", err, raw)
	}
	return doc
}

func sarifRunOf(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	runs, ok := doc["runs"].([]any)
	if !ok || len(runs) != 1 {
		t.Fatalf(`runs = %v, want exactly one run`, doc["runs"])
	}
	run, ok := runs[0].(map[string]any)
	if !ok {
		t.Fatalf("runs[0] = %v, want object", runs[0])
	}
	return run
}

func sarifDriverOf(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	tool, ok := run["tool"].(map[string]any)
	if !ok {
		t.Fatalf("tool = %v, want object", run["tool"])
	}
	driver, ok := tool["driver"].(map[string]any)
	if !ok {
		t.Fatalf("tool.driver = %v, want object", tool["driver"])
	}
	return driver
}

// sarifArray requires a JSON array member and reports nil (absent/null) arrays
// as a failure, so a `null` results list cannot slip through.
func sarifArray(t *testing.T, parent map[string]any, key string) []any {
	t.Helper()
	v, ok := parent[key]
	if !ok {
		t.Fatalf("%s missing from SARIF document", key)
	}
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("%s = %v, want JSON array (not null)", key, v)
	}
	return arr
}

// TestSarifRulesDeclared (CP 1.4) pins the SARIF envelope and the rule/result
// cross-references: three diagnostics over two rules must declare exactly two
// rules, and every result must point at the right declared rule index.
func TestSarifRulesDeclared(t *testing.T) {
	rep := &Report{Diagnostics: []Diagnostic{
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN", Severity: "warning",
			File: "a.c", Line: 7, Column: 101, Message: "line exceeds 100 columns"},
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-RECURSION", Severity: "error",
			File: "a.c", Line: 3, Message: "recursive call detected"},
		{Gate: "L3-tests", Tool: "tartarus-tests", RuleID: "T-L1-LINE-LEN", Severity: "info",
			File: "b.c", Line: 12, Message: "line exceeds 100 columns"},
	}}

	raw, err := SARIF(rep, "9.9.9-test")
	if err != nil {
		t.Fatalf("SARIF: %v", err)
	}
	doc := decodeSARIF(t, raw)

	if got, want := doc["version"], "2.1.0"; got != want {
		t.Errorf("version = %v, want %q", got, want)
	}
	if got, want := doc["$schema"], "https://json.schemastore.org/sarif-2.1.0.json"; got != want {
		t.Errorf("$schema = %v, want %q", got, want)
	}

	run := sarifRunOf(t, doc)
	driver := sarifDriverOf(t, run)
	if got, want := driver["name"], "Tartarus"; got != want {
		t.Errorf("tool.driver.name = %v, want %q", got, want)
	}
	if got, want := driver["version"], "9.9.9-test"; got != want {
		t.Errorf("tool.driver.version = %v, want %q", got, want)
	}
	if got, want := driver["informationUri"], "https://github.com/itsAndrewHolder/Tartarus"; got != want {
		t.Errorf("tool.driver.informationUri = %v, want %q", got, want)
	}

	rules := sarifArray(t, driver, "rules")
	if len(rules) != 2 {
		t.Fatalf("driver.rules length = %d, want 2 (one per distinct RuleID)", len(rules))
	}
	// First-appearance order: T-L1-LINE-LEN, then T-L1-NO-RECURSION.
	wantRuleIDs := []string{"T-L1-LINE-LEN", "T-L1-NO-RECURSION"}
	for i, want := range wantRuleIDs {
		rule, ok := rules[i].(map[string]any)
		if !ok {
			t.Fatalf("rules[%d] = %v, want object", i, rules[i])
		}
		if got := rule["id"]; got != want {
			t.Errorf("rules[%d].id = %v, want %q", i, got, want)
		}
		if sd, ok := rule["shortDescription"].(map[string]any); !ok || strings.TrimSpace(sd["text"].(string)) == "" {
			t.Errorf("rules[%d].shortDescription.text is missing or empty", i)
		}
		if help, ok := rule["help"].(map[string]any); ok {
			if text, _ := help["text"].(string); strings.TrimSpace(text) == "" {
				t.Errorf("rules[%d].help.text is empty", i)
			}
		}
	}

	results := sarifArray(t, run, "results")
	if len(results) != 3 {
		t.Fatalf("results length = %d, want 3", len(results))
	}
	declared := map[string]int{}
	for i, r := range rules {
		rule := r.(map[string]any)
		declared[rule["id"].(string)] = i
	}
	wantLevels := []string{"warning", "error", "note"} // note for severity "info"
	for i, r := range results {
		res, ok := r.(map[string]any)
		if !ok {
			t.Fatalf("results[%d] = %v, want object", i, r)
		}
		ruleID, _ := res["ruleId"].(string)
		idx, ok := declared[ruleID]
		if !ok {
			t.Errorf("results[%d].ruleId %q is not declared in tool.driver.rules", i, ruleID)
			continue
		}
		gotIdx, ok := res["ruleIndex"].(float64)
		if !ok {
			t.Errorf("results[%d].ruleIndex = %v, want number", i, res["ruleIndex"])
		} else if int(gotIdx) != idx {
			t.Errorf("results[%d].ruleIndex = %d, want %d for %q", i, int(gotIdx), idx, ruleID)
		}
		if got := res["level"]; got != wantLevels[i] {
			t.Errorf("results[%d].level = %v, want %q", i, got, wantLevels[i])
		}
		if msg, ok := res["message"].(map[string]any); !ok {
			t.Errorf("results[%d].message missing", i)
		} else if text, _ := msg["text"].(string); text == "" {
			t.Errorf("results[%d].message.text is empty", i)
		}
	}

	// An empty report must still emit [] for results and rules.
	emptyRaw, err := SARIF(&Report{}, "")
	if err != nil {
		t.Fatalf("SARIF(empty): %v", err)
	}
	emptyDoc := decodeSARIF(t, emptyRaw)
	emptyRun := sarifRunOf(t, emptyDoc)
	if got := sarifArray(t, emptyRun, "results"); len(got) != 0 {
		t.Errorf("empty report results = %v, want []", got)
	}
	if got := sarifArray(t, sarifDriverOf(t, emptyRun), "rules"); len(got) != 0 {
		t.Errorf("empty report rules = %v, want []", got)
	}
	if bytes.Contains(emptyRaw, []byte("null")) {
		t.Errorf("empty report SARIF contains null:\n%s", emptyRaw)
	}
}

// TestSarifFingerprints (CP 1.4) pins partialFingerprints and the relative-URI
// rule: every emitted fingerprint equals the diagnostic fingerprint and no URI
// starts with "/".
func TestSarifFingerprints(t *testing.T) {
	withFP := Diagnostic{
		Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN", Severity: "warning",
		File: "/workspace/src/a/b.c", Line: 4, Column: 101, Message: "line exceeds 100 columns",
		Fingerprint: "deadbeefdeadbeef", Occurrences: 2,
	}
	computed := Diagnostic{
		Gate: "L3-tests", Tool: "tartarus-tests", RuleID: "T-L1-NO-RECURSION", Severity: "error",
		File: "/workspace/b.c", Line: 9, Message: "recursive call detected",
	}
	wantComputed := computeFingerprint(computed)

	rep := &Report{Diagnostics: []Diagnostic{withFP, computed}}
	raw, err := SARIF(rep, "1.2.3")
	if err != nil {
		t.Fatalf("SARIF: %v", err)
	}
	results := sarifArray(t, sarifRunOf(t, decodeSARIF(t, raw)), "results")
	if len(results) != 2 {
		t.Fatalf("results length = %d, want 2", len(results))
	}

	want := []struct {
		fp  string
		uri string
	}{
		{"deadbeefdeadbeef", "a/b.c"},
		{wantComputed, "b.c"},
	}
	for i, w := range want {
		res := results[i].(map[string]any)
		fps, ok := res["partialFingerprints"].(map[string]any)
		if !ok {
			t.Fatalf("results[%d].partialFingerprints = %v, want object", i, res["partialFingerprints"])
		}
		if got := fps[sarifFingerprintKey]; got != w.fp {
			t.Errorf("results[%d].partialFingerprints[%q] = %v, want %q", i, sarifFingerprintKey, got, w.fp)
		}
		locs, ok := res["locations"].([]any)
		if !ok || len(locs) != 1 {
			t.Fatalf("results[%d].locations = %v, want one location", i, res["locations"])
		}
		physical := locs[0].(map[string]any)["physicalLocation"].(map[string]any)
		uri := physical["artifactLocation"].(map[string]any)["uri"].(string)
		if uri != w.uri {
			t.Errorf("results[%d] uri = %q, want %q", i, uri, w.uri)
		}
		if strings.HasPrefix(uri, "/") || strings.Contains(uri, "\\") {
			t.Errorf("results[%d] uri %q is not a relative forward-slash path", i, uri)
		}
	}

	// The report itself must not be fingerprinted by the SARIF pass.
	if computed.Fingerprint != "" {
		t.Errorf("SARIF mutated the report: computed.Fingerprint = %q", computed.Fingerprint)
	}
}

// TestJSONOutputUnchanged (CP 1.4) pins that --format sarif never mutates the
// report: the plain JSON encoding is byte-identical before and after SARIF(),
// and that encoding carries no SARIF-only keys.
func TestJSONOutputUnchanged(t *testing.T) {
	rep := &Report{
		ReportSchema: ReportSchemaVersion,
		Status:       StatusFail,
		Phase:        PhaseVerify,
		Slice:        "slice",
		Attempt:      2,
		Gates:        []GateResult{{Name: "L1", Status: StatusFail, DurationMs: 12}},
		Diagnostics: []Diagnostic{
			{
				Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN",
				Severity: "warning", File: "/workspace/src/a/b.c", Line: 7, Column: 101,
				Message: "line exceeds 100 columns", Fingerprint: "aaaaaaaabbbbbbbb",
				Occurrences: 2, RepeatOfAttempt: 1,
				Related: []Location{{File: "a/b.c", Line: 9, Message: "related"}},
				Fixes: []Fix{{
					ID:            "fix-1",
					Range:         Range{StartLine: 7, StartCol: 101, EndLine: 7, EndCol: 120},
					Replacement:   "/* wrapped */",
					Applicability: ApplicabilityMachine,
				}},
			},
			{
				Gate: "L3-tests", Tool: "tartarus-tests", RuleID: "T-L1-NO-RECURSION",
				Severity: "error", File: "b.c", Line: 3,
				Message: "recursive call detected", Occurrences: 1,
			},
		},
	}
	FingerprintAll(rep.Diagnostics)

	before, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatalf("marshal before: %v", err)
	}
	if _, err := SARIF(rep, "1.2.3"); err != nil {
		t.Fatalf("SARIF: %v", err)
	}
	after, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatalf("marshal after: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("SARIF mutated the report.\nbefore:\n%s\nafter:\n%s", before, after)
	}

	var asMap map[string]any
	if err := json.Unmarshal(after, &asMap); err != nil {
		t.Fatalf("unmarshal report JSON: %v", err)
	}
	if _, ok := asMap["$schema"]; ok {
		t.Errorf("--json report output must not contain a $schema key")
	}
	if _, ok := asMap["runs"]; ok {
		t.Errorf("--json report output must not contain SARIF runs")
	}
}

// TestSarifCWETags (CP 8.17): a SARIF report for failing fixtures carries
// the conventional external/cwe/cwe-<n> tags on each rule descriptor, with
// the source of every tag named, and a rule without CWE claims carries none.
func TestSarifCWETags(t *testing.T) {
	// Findings as the fixtures report them: testdata/misra25/r17_7/neg_plain
	// (T-M25-R17-7 at r17_7.c:13), testdata/negative/61_asan_located
	// (T-L4-ASAN-UBSAN) and testdata/negative/27_line_length (no CWE).
	rep := &Report{Diagnostics: []Diagnostic{
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-M25-R17-7", Severity: "error",
			File: "r17_7.c", Line: 13, Message: "return value discarded"},
		{Gate: "L4-asan-ubsan", Tool: "asan", RuleID: "T-L4-ASAN-UBSAN", Severity: "error",
			File: "located.c", Line: 8, Message: "stack-buffer-overflow"},
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN", Severity: "warning",
			File: "a.c", Line: 7, Message: "line exceeds 100 columns"},
	}}
	raw, err := SARIF(rep, "9.9.9-test")
	if err != nil {
		t.Fatal(err)
	}
	rules := sarifArray(t, sarifDriverOf(t, sarifRunOf(t, decodeSARIF(t, raw))), "rules")
	props := map[string]map[string]any{}
	for _, r := range rules {
		rm := r.(map[string]any)
		p, _ := rm["properties"].(map[string]any)
		props[rm["id"].(string)] = p
	}
	tags := func(id string) []string {
		var out []string
		if arr, ok := props[id]["tags"].([]any); ok {
			for _, x := range arr {
				out = append(out, x.(string))
			}
		}
		return out
	}
	has := func(list []string, want string) bool {
		for _, x := range list {
			if x == want {
				return true
			}
		}
		return false
	}
	if got := tags("T-M25-R17-7"); !has(got, "external/cwe/cwe-252") {
		t.Errorf("T-M25-R17-7 tags = %v, want external/cwe/cwe-252", got)
	}
	if src, _ := props["T-M25-R17-7"]["cwe-tartarus"].([]any); len(src) == 0 {
		t.Error("T-M25-R17-7: cwe-tartarus source list missing")
	}
	for _, want := range []string{"external/cwe/cwe-787", "external/cwe/cwe-121"} {
		if got := tags("T-L4-ASAN-UBSAN"); !has(got, want) {
			t.Errorf("T-L4-ASAN-UBSAN tags = %v, want %s", got, want)
		}
	}
	if got := tags("T-L1-LINE-LEN"); len(got) != 0 {
		t.Errorf("T-L1-LINE-LEN carries CWE tags %v; it has no claim", got)
	}
	// Every tag must name a source: the union of the two source lists.
	for id, p := range props {
		srcs := map[string]bool{}
		for _, k := range []string{"cwe-misra-c2025-addendum-5", "cwe-tartarus"} {
			if arr, ok := p[k].([]any); ok {
				for _, x := range arr {
					srcs[cwe.SARIFTag(x.(string))] = true
				}
			}
		}
		for _, tg := range tags(id) {
			if !srcs[tg] {
				t.Errorf("%s: tag %s has no source", id, tg)
			}
		}
	}
}

// TestRuleCWEMisraOnlyForEnforcedGuidelines (CP 8.17): a rule inherits MISRA
// Addendum 5 tags only from guidelines it fully enforces. T-M25-R17-7 enforces
// Rule 17.7 (no Addendum ids) and only part of Dir 4.7, so it must not carry
// Dir 4.7's memory-safety ids.
func TestRuleCWEMisraOnlyForEnforcedGuidelines(t *testing.T) {
	doc, ok := LookupRule("T-M25-R17-7")
	if !ok {
		t.Fatal("T-M25-R17-7 not registered")
	}
	if len(doc.CWEMisra) != 0 {
		t.Errorf("T-M25-R17-7 inherits MISRA tags %v from a partly enforced guideline", doc.CWEMisra)
	}
	withMisra := 0
	for _, r := range AllRegisteredRules() {
		withMisra += len(r.CWEMisra)
	}
	t.Logf("%d MISRA-sourced rule tags across the registry", withMisra)
}

// TestRuleGuidelinesResolve (CP 8.17): every guideline a registered rule
// names resolves to a guideline of the facts table, so withCWE can never
// silently drop a rule's MISRA tags through a misspelt id.
func TestRuleGuidelinesResolve(t *testing.T) {
	tb, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range AllRegisteredRules() {
		for _, g := range r.Guidelines {
			if r.Selftest { // the pipeline selftest names the placeholder 0.0
				break
			}
			if _, ok := tb.Lookup(misra.CanonicalGuidelineID(g)); !ok {
				t.Errorf("%s: guideline %q does not resolve to the facts table", r.ID, g)
			}
		}
		if r.CWE == nil || r.CWEMisra == nil || r.CWETartarus == nil {
			t.Errorf("%s: CWE fields must be empty lists, never null", r.ID)
		}
	}
}
