package diag

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestEveryRegisteredRuleHasHintAndExplain(t *testing.T) {
	// 1. Every statically registered RuleDoc (including selftest rules) must be complete.
	for _, doc := range AllRegisteredRules() {
		if doc.ID == "" || doc.Layer == "" || doc.Summary == "" ||
			doc.Rationale == "" || doc.Hint == "" || doc.Example == "" {
			t.Fatalf("incomplete RuleDoc in registry: %+v", doc)
		}
	}
	// Selftest rules must never appear in release AllRules() / explain --list.
	for _, doc := range AllRules() {
		if doc.Selftest {
			t.Fatalf("selftest rule %q leaked into AllRules()", doc.ID)
		}
	}
	if doc, ok := LookupRule("T-M25-R0-0"); !ok || !doc.Selftest {
		t.Fatalf("T-M25-R0-0 must be registered with Selftest=true; got ok=%v doc=%+v", ok, doc)
	}

	// 2. Scan all Go & C++ sources for emitted "T-*" rule ID literals and assert every single
	//    one resolves via LookupRule with non-empty Summary, Rationale, Hint, and Example.
	re := regexp.MustCompile(`"(T-[A-Z0-9_-]+)"`)
	scanRoots := []string{
		filepath.Join("..", "..", "cmd"),
		filepath.Join("..", "..", "internal"),
		filepath.Join("..", "..", "tools", "tartarus-lint", "src"),
	}
	found := make(map[string]string)

	for _, root := range scanRoots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if strings.HasSuffix(name, "_test.go") {
				return nil
			}
			if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".cpp") && !strings.HasSuffix(name, ".h") {
				return nil
			}
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				id := m[1]
				// Skip bare prefix stems like "T-MISRA-" or "T-CPPCHECK-".
				if strings.HasSuffix(id, "-") {
					continue
				}
				found[id] = path
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}

	if len(found) < 50 {
		t.Fatalf("expected >= 50 rule IDs in codebase, got %d", len(found))
	}
	for id, srcPath := range found {
		doc, ok := LookupRule(id)
		if !ok {
			t.Errorf("rule ID %q (referenced in %s) is missing from internal/diag/rules.go", id, srcPath)
			continue
		}
		if doc.Summary == "" || doc.Rationale == "" || doc.Hint == "" || doc.Example == "" {
			t.Errorf("rule ID %q (referenced in %s) has empty field in RuleDoc: %+v", id, srcPath, doc)
		}
	}

	// 3. Verify dynamic rule families resolve cleanly.
	for _, dynID := range []string{
		"T-MISRA-10.3",
		"T-MISRA-15.4",
		"T-CPPCHECK-variableScope",
		"T-CPPCHECK-nullPointerRedundantCheck",
		"T-L4-GCC-O0-COMPILE",
		"T-L4-COVERAGE-LINE",
		"T-L5-CBMC-TIMEOUT",
		"T-CLANG-TIDY-bugprone-branch-clone",
	} {
		doc, ok := LookupRule(dynID)
		if !ok || doc.Summary == "" || doc.Hint == "" || doc.Example == "" {
			t.Fatalf("dynamic lookup failed for %q: ok=%v doc=%+v", dynID, ok, doc)
		}
	}
}

func TestReportEnrichHintsNeverBlank(t *testing.T) {
	rep := Report{
		Status: StatusFail,
		Phase:  PhaseVerify,
		Diagnostics: []Diagnostic{
			{Gate: "L1-gcc", Tool: "gcc", RuleID: "T-GCC", Severity: "error", Message: "err"},
			{Gate: "L1-cppcheck", Tool: "cppcheck", RuleID: "T-MISRA-10.3", Severity: "error", Message: "m"},
			{Gate: "L4-asan-ubsan", Tool: "clang-20", RuleID: "T-L4-ASAN-UBSAN", Severity: "error", Message: "ub"},
			{Gate: "L5-cbmc", Tool: "cbmc", RuleID: "T-L5-CBMC-TIMEOUT", Severity: "error", Message: "to"},
			{Gate: "custom", Tool: "custom", RuleID: "T-FUTURE-GATE", Severity: "error", Message: "future"},
		},
	}
	SortAndDedupe(&rep)
	for _, d := range rep.Diagnostics {
		if strings.TrimSpace(d.Hint) == "" {
			t.Fatalf("expected non-blank hint after EnrichHints for %+v", d)
		}
	}
}

// agentNativeSamples is one synthesized rule from each dynamic family of
// LookupRule (MISRA, Cppcheck, clang-tidy, GCC, Clang, L4 compile suffix).
var agentNativeSamples = []string{
	"T-MISRA-10.4", "T-CPPCHECK-nullPointer", "T-CLANG-TIDY-bugprone-macro-parentheses",
	"T-GCC-Wconversion", "T-CLANG-Wshadow", "T-L4-MSAN-COMPILE",
}

// TestEveryRuleIsAgentNative (CP 1.6, Axiom 5) checks every static rule and
// one synthesized rule per dynamic family: fingerprint inputs from the fixed
// set, a valid fix kind, a reason when there is no mechanical fix, and no
// copy-pasted reason used for more than 10 rules.
func TestEveryRuleIsAgentNative(t *testing.T) {
	docs := AllRegisteredRules()
	for _, id := range agentNativeSamples {
		doc, ok := LookupRule(id)
		if !ok {
			t.Fatalf("dynamic family sample %s does not resolve", id)
		}
		docs = append(docs, doc)
	}
	reasons := map[string]int{}
	machine := 0
	for _, doc := range docs {
		if err := CheckAgentNative(doc); err != nil {
			t.Errorf("not agent-native: %v", err)
		}
		if doc.FixKind == FixKindNone {
			reasons[doc.NoMechanicalFix]++
		}
		if doc.FixKind == FixKindMachine {
			machine++
		}
	}
	for r, n := range reasons {
		if n > 10 {
			t.Errorf("no_mechanical_fix reason used %d times (max 10): %q", n, r)
		}
	}
	// Only rules with a working producer and a test may claim a machine fix.
	producers := []string{"T-L1-PROVENANCE-STAMP", "T-L1-ASSERT-FORM", "T-L1-LINE-LEN", "T-M25-R11-11", "T-M25-R17-13", "T-MISRA-10.3", "T-MISRA-15.6"}
	for _, rule := range producers {
		if doc, _ := LookupRule(rule); doc.FixKind != FixKindMachine {
			t.Errorf("%s must have a machine fix producer", rule)
		}
	}
	if machine != len(producers) {
		t.Errorf("%d machine-fix rules, want %d with producers", machine, len(producers))
	}
}

// TestAgentNativeDetectsMissingReason proves the checker is not vacuous: a
// copy of a registry entry without its reason must fail.
func TestAgentNativeDetectsMissingReason(t *testing.T) {
	doc, ok := LookupRule("T-L1-NO-RECURSION")
	if !ok {
		t.Fatal("T-L1-NO-RECURSION missing from the registry")
	}
	if err := CheckAgentNative(doc); err != nil {
		t.Fatalf("baseline entry should pass: %v", err)
	}
	doc.NoMechanicalFix = ""
	if CheckAgentNative(doc) == nil {
		t.Fatal("entry with fix kind none and no reason passed the checker")
	}
	doc.FingerprintInputs = nil
	if CheckAgentNative(doc) == nil {
		t.Fatal("entry without fingerprint inputs passed the checker")
	}
}

// TestRecursionHintNamesVec (CP 7.7, Q22) pins the T-L1-NO-RECURSION fix
// guidance: the hint names the t_vec worklist and how to generate a vec for a
// frame struct, the no-mechanical-fix reason names the frame struct, the
// explain text states the tier scope and the C23 case, and tartarus-lint emits
// the registry hint verbatim with its message (a fingerprint input) unchanged.
func TestRecursionHintNamesVec(t *testing.T) {
	doc, ok := LookupRule("T-L1-NO-RECURSION")
	if !ok {
		t.Fatal("T-L1-NO-RECURSION missing from the registry")
	}
	for _, want := range []string{
		"worklist", "t_vec", "core/t_vec", "frame struct",
		"tartarus gen container --kind vec --type <frame_t> --type-header <file.h>",
		"push that frame back", "before pushing the child", "FULL",
	} {
		if !strings.Contains(doc.Hint, want) {
			t.Errorf("hint lacks %q: %q", want, doc.Hint)
		}
	}
	if doc.NoMechanicalFix != "needs a frame struct for the locals" {
		t.Errorf("no_mechanical_fix = %q", doc.NoMechanicalFix)
	}
	for _, want := range []string{"Rule 17.2", "Tiers 0-3", "foreign_quarantine", "mode: adopted", "C23", "C89 terms"} {
		if !strings.Contains(doc.Rationale, want) {
			t.Errorf("explain text lacks %q", want)
		}
	}
	for _, want := range []string{"walk_vec_push", "walk_vec_pop", "--type-header"} {
		if !strings.Contains(doc.Example, want) {
			t.Errorf("example lacks %q", want)
		}
	}
	if strings.Join(doc.FingerprintInputs, ",") != "rule,gate,file,message" {
		t.Errorf("fingerprint inputs changed: %v", doc.FingerprintInputs)
	}

	src, err := os.ReadFile(filepath.Join("..", "..", "tools", "tartarus-lint", "src", "checks_ast.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`(?s)addDiag\("T-L1-NO-RECURSION",(.*?)\);`).FindSubmatch(src)
	if call == nil {
		t.Fatal("no T-L1-NO-RECURSION addDiag call in checks_ast.cpp")
	}
	lits := regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`).FindAllSubmatch(call[1], -1)
	var parts []string
	for _, l := range lits {
		parts = append(parts, string(l[1]))
	}
	// Literals: the message prefix, the message suffix, then the hint pieces.
	if len(parts) < 3 || parts[0] != "Recursion detected involving function '" || parts[1] != "'." {
		t.Fatalf("lint message changed (fingerprint input): %q", parts)
	}
	if got := strings.Join(parts[2:], ""); got != RecursionHint {
		t.Errorf("lint hint drifted from diag.RecursionHint:\nlint: %q\ndiag: %q", got, RecursionHint)
	}
}

// TestEveryRuleHasDialectTag (CP 8.1, C23 QC / C++ users) verifies every
// static and dynamic rule declares a valid claim ("misra" or "tartarus") and a
// non-empty dialect list from {c89,c99,c11,c17,c23,cxx17,cxx20,cxx23}, and
// that no MISRA-claim rule lists c23 or C++.
func TestEveryRuleHasDialectTag(t *testing.T) {
	docs := AllRegisteredRules()
	for _, id := range agentNativeSamples {
		doc, ok := LookupRule(id)
		if !ok {
			t.Fatalf("dynamic family sample %s does not resolve", id)
		}
		docs = append(docs, doc)
	}
	for _, doc := range docs {
		if err := CheckDialectTag(doc); err != nil {
			t.Errorf("bad dialect tag: %v", err)
		}
	}
	// Non-vacuity: missing claim, empty dialects, unknown dialect, and MISRA on
	// C23 or C++ must all be rejected.
	bad := []RuleDoc{
		{ID: "T-TEST-NOCLAIM", Claim: "", Dialects: []string{"c89"}},
		{ID: "T-TEST-NODIALECT", Claim: ClaimTartarus, Dialects: nil},
		{ID: "T-TEST-BADDIALECT", Claim: ClaimTartarus, Dialects: []string{"c98"}},
		{ID: "T-TEST-MISRA-C23", Claim: ClaimMisra, Dialects: []string{"c89", "c23"}},
		{ID: "T-TEST-MISRA-CXX", Claim: ClaimMisra, Dialects: []string{"c89", "cxx17"}},
		// CP 8.15: a rule carrying a MISRA guideline records the claim's scope.
		{ID: "T-TEST-GUIDE-NOSCOPE", Claim: ClaimTartarus, Dialects: dialectsAllCAndCx, Guidelines: []string{"Dir 4.9"}},
		{ID: "T-TEST-GUIDE-C23", Claim: ClaimTartarus, Dialects: dialectsAllCAndCx, Guidelines: []string{"Dir 4.9"}, GuidelineDialects: []string{"c17", "c23"}},
		{ID: "T-TEST-GUIDE-OUTSIDE", Claim: ClaimTartarus, Dialects: []string{"c23"}, Guidelines: []string{"Dir 4.9"}, GuidelineDialects: []string{"c17"}},
		{ID: "T-TEST-SCOPE-NOGUIDE", Claim: ClaimTartarus, Dialects: dialectsAllCAndCx, GuidelineDialects: []string{"c17"}},
		{ID: "T-TEST-OWNSEV-NOGUIDE", Claim: ClaimTartarus, Dialects: dialectsAllCAndCx, OwnSeverity: true},
		{ID: "T-TEST-OWNSEV-MISRA", Claim: ClaimMisra, Dialects: dialectsMisraC, Guidelines: []string{"Dir 4.9"}, GuidelineDialects: dialectsMisraC, OwnSeverity: true},
	}
	for _, doc := range bad {
		if CheckDialectTag(doc) == nil {
			t.Errorf("expected CheckDialectTag to reject %+v", doc)
		}
	}
}

// TestParseTartarusLintJSONFixes (CP 8.1) verifies structured fixes[] emitted
// by tartarus-lint round-trip into Diagnostic.Fixes and validate against
// schemas/report.v2.json.
func TestParseTartarusLintJSONFixes(t *testing.T) {
	raw := `[
  {
    "rule_id": "T-M25-R0-0",
    "severity": "error",
    "file": "r0_0.c",
    "line": 5,
    "column": 14,
    "message": "Selftest rule T-M25-R0-0 matched function 'm25_example_bad'.",
    "hint": "Rename the selftest function from 'm25_example_bad' to 'm25_example_ok'.",
    "fixes": [
      {
        "id": "T-M25-R0-0-rename",
        "file": "r0_0.c",
        "start_line": 5,
        "start_col": 14,
        "end_line": 5,
        "end_col": 29,
        "replacement": "m25_example_ok",
        "applicability": "suggested"
      }
    ]
  }
]`
	ds, err := ParseTartarusLintJSON("L1-tartarus-lint", raw)
	if err != nil {
		t.Fatalf("ParseTartarusLintJSON: %v", err)
	}
	if len(ds) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(ds))
	}
	if len(ds[0].Fixes) != 1 {
		t.Fatalf("got %d fixes, want 1", len(ds[0].Fixes))
	}
	fx := ds[0].Fixes[0]
	if fx.ID != "T-M25-R0-0-rename" || fx.Replacement != "m25_example_ok" || fx.Applicability != ApplicabilitySuggested {
		t.Fatalf("unexpected fix metadata: %+v", fx)
	}
	if fx.Range.StartLine != 5 || fx.Range.StartCol != 14 || fx.Range.EndLine != 5 || fx.Range.EndCol != 29 {
		t.Fatalf("unexpected fix range: %+v", fx.Range)
	}
	rep := Report{
		Status:      StatusFail,
		Phase:       PhaseVerify,
		Gates:       []GateResult{{Name: "L1-tartarus-lint", Status: StatusFail}},
		Diagnostics: ds,
	}
	SortAndDedupe(&rep)
	schemaPath := filepath.Join("..", "..", "schemas", "report.v2.json")
	schema, err := LoadSchemaFile(schemaPath)
	if err != nil {
		t.Fatalf("LoadSchemaFile: %v", err)
	}
	rawRep, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	var doc any
	if err := json.Unmarshal(rawRep, &doc); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if errs := ValidateJSON(schema, doc); len(errs) > 0 {
		t.Fatalf("report.v2.json rejected diagnostic with fixes[]: %v", errs)
	}
}

// TestSortAndDedupeDropsCppcheckWhenNativeCovers (CP 8.1) proves that
// SortAndDedupe drops a Cppcheck-derived T-MISRA-<g> diagnostic when a native
// T-M25-* or legacy-owner rule covering the same guideline fires at the same
// file:line, while preserving findings on other lines or guidelines.
func TestSortAndDedupeDropsCppcheckWhenNativeCovers(t *testing.T) {
	// Register a temporary rule with Guidelines=["8.18", "Dir 4.9"] for testing
	// without adding any real MISRA rule permanently in CP 8.1 (package diag
	// tests run serially, never t.Parallel while mutating ruleRegistry).
	const tmpID = "T-M25-TEST-DEDUPE"
	ruleRegistry[tmpID] = RuleDoc{
		ID:                tmpID,
		Layer:             "L1",
		Summary:           "Test rule",
		Rationale:         "Test",
		Hint:              "Test",
		Example:           "Test",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "test only",
		FaultClass:        FaultStatic,
		Guidelines:        []string{"8.18", "Dir 4.9"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
		Selftest:          true,
	}
	defer delete(ruleRegistry, tmpID)

	rep := Report{
		Status: StatusFail,
		Phase:  PhaseVerify,
		Diagnostics: []Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: tmpID, Severity: "error", File: "a.c", Line: 10, Column: 1, Message: "native 8.18/Dir 4.9"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-8.18", Severity: "error", File: "./a.c", Line: 10, Column: 5, Message: "cppcheck 8.18"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-DIR-4.9", Severity: "error", File: "a.c", Line: 10, Column: 2, Message: "cppcheck dir 4.9"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-8.18", Severity: "error", File: "a.c", Line: 11, Column: 1, Message: "cppcheck 8.18 other line"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-10.3", Severity: "error", File: "a.c", Line: 10, Column: 1, Message: "cppcheck other guideline"},
		},
	}
	SortAndDedupe(&rep)
	if len(rep.Diagnostics) != 3 {
		t.Fatalf("got %d diagnostics, want 3 (same-line 8.18 and Dir 4.9 cppcheck dropped): %+v", len(rep.Diagnostics), rep.Diagnostics)
	}
	for _, d := range rep.Diagnostics {
		if (d.RuleID == "T-MISRA-8.18" || d.RuleID == "T-MISRA-DIR-4.9") && d.Line == 10 {
			t.Fatalf("duplicate Cppcheck %s at a.c:10 was not dropped: %+v", d.RuleID, rep.Diagnostics)
		}
	}
}

// TestMisraTierSeverityMapping (CP 8.1) proves that a MISRA C:2025 Required
// guideline is Mandatory in Tier 0 (GRP) and Required in Tier 1, and that
// ApplyComplianceSeverity maps Advisory to error in Tier 0 vs warning in Tier 1.
func TestMisraTierSeverityMapping(t *testing.T) {
	// Rule 8.18 is Required in MISRA C:2025 -> mandatory under Tier 0 GRP, required in Tier 1.
	cat0, ok := MisraCategoryForCompliance("T-MISRA-8.18", "portable")
	if !ok || cat0 != "mandatory" {
		t.Fatalf("Tier 0 (portable) Rule 8.18 = (%q, %v), want (mandatory, true)", cat0, ok)
	}
	cat0Alias, ok := MisraCategoryForCompliance("T-MISRA-8.18", "tier0")
	if !ok || cat0Alias != "mandatory" {
		t.Fatalf("Tier 0 (tier0) Rule 8.18 = (%q, %v), want (mandatory, true)", cat0Alias, ok)
	}
	cat1, ok := MisraCategoryForCompliance("T-MISRA-8.18", "c89_lp64")
	if !ok || cat1 != "required" {
		t.Fatalf("Tier 1 (c89_lp64) Rule 8.18 = (%q, %v), want (required, true)", cat1, ok)
	}
	cat1Alias, ok := MisraCategoryForCompliance("T-MISRA-8.18", "tier1")
	if !ok || cat1Alias != "required" {
		t.Fatalf("Tier 1 (tier1) Rule 8.18 = (%q, %v), want (required, true)", cat1Alias, ok)
	}

	// Rule 8.9 is Advisory in MISRA C:2025 -> Required (error) in Tier 0, Advisory (warning) in Tier 1.
	ds0 := []Diagnostic{{RuleID: "T-MISRA-8.9", Severity: "error"}}
	ApplyComplianceSeverity(ds0, "portable")
	if ds0[0].Severity != "error" {
		t.Fatalf("Tier 0 Advisory Rule 8.9 severity = %q, want error", ds0[0].Severity)
	}
	ds1 := []Diagnostic{{RuleID: "T-MISRA-8.9", Severity: "error"}}
	ApplyComplianceSeverity(ds1, "c89_lp64")
	if ds1[0].Severity != "warning" {
		t.Fatalf("Tier 1 Advisory Rule 8.9 severity = %q, want warning", ds1[0].Severity)
	}
}

// TestTentativeDefRuleGuidelinesAndDedupe (CP 8.2) verifies that
// T-L1-NO-TENTATIVE-DEF declares Guidelines 8.18 and 8.19, renders both in
// explain output, and deduplicates Cppcheck T-MISRA-8.18/8.19 at the same
// file:line.
func TestTentativeDefRuleGuidelinesAndDedupe(t *testing.T) {
	doc, ok := LookupRule("T-L1-NO-TENTATIVE-DEF")
	if !ok {
		t.Fatal("T-L1-NO-TENTATIVE-DEF not found in ruleRegistry")
	}
	wantGuidelines := []string{"8.18", "8.19"}
	if len(doc.Guidelines) != len(wantGuidelines) ||
		doc.Guidelines[0] != wantGuidelines[0] ||
		doc.Guidelines[1] != wantGuidelines[1] {
		t.Fatalf("T-L1-NO-TENTATIVE-DEF Guidelines = %v, want %v", doc.Guidelines, wantGuidelines)
	}
	human := FormatRuleHuman(doc)
	if !strings.Contains(human, "8.18") || !strings.Contains(human, "8.19") {
		t.Fatalf("FormatRuleHuman(T-L1-NO-TENTATIVE-DEF) missing 8.18/8.19:\n%s", human)
	}

	rep := Report{
		Phase: PhaseVerify,
		Diagnostics: []Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-TENTATIVE-DEF", Severity: "error", File: "a.c", Line: 5, Column: 13, Message: "Tentative definition 'x' in .c file is forbidden."},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-8.18", Severity: "error", File: "a.c", Line: 5, Column: 1, Message: "cppcheck 8.18"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-TENTATIVE-DEF", Severity: "error", File: "b.c", Line: 7, Column: 20, Message: "Explicit extern object declaration 'y' inside .c file is forbidden."},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-8.19", Severity: "error", File: "b.c", Line: 7, Column: 1, Message: "cppcheck 8.19"},
		},
	}
	SortAndDedupe(&rep)
	if len(rep.Diagnostics) != 2 {
		t.Fatalf("got %d diagnostics, want 2 (duplicate Cppcheck 8.18 and 8.19 dropped): %+v", len(rep.Diagnostics), rep.Diagnostics)
	}
	for _, d := range rep.Diagnostics {
		if d.RuleID != "T-L1-NO-TENTATIVE-DEF" {
			t.Fatalf("unexpected surviving diagnostic %+v", d)
		}
	}
}

// TestR177RuleMetadataAndDedupe (CP 8.4) verifies T-M25-R17-7 guidelines,
// suggested fix kind, symbol-keyed fingerprinting, tier severity, and Cppcheck
// deduplication for both Rule 17.7 and Dir 4.7.
func TestR177RuleMetadataAndDedupe(t *testing.T) {
	doc, ok := LookupRule("T-M25-R17-7")
	if !ok {
		t.Fatal("T-M25-R17-7 not found in ruleRegistry")
	}
	if doc.FixKind != FixKindSuggested {
		t.Fatalf("T-M25-R17-7 FixKind = %q, want %q", doc.FixKind, FixKindSuggested)
	}
	wantGuidelines := []string{"17.7", "Dir 4.7"}
	if len(doc.Guidelines) != len(wantGuidelines) ||
		doc.Guidelines[0] != wantGuidelines[0] ||
		doc.Guidelines[1] != wantGuidelines[1] {
		t.Fatalf("T-M25-R17-7 Guidelines = %v, want %v", doc.Guidelines, wantGuidelines)
	}
	if strings.Join(doc.FingerprintInputs, ",") != "rule,file,symbol" {
		t.Fatalf("T-M25-R17-7 FingerprintInputs = %v, want [rule file symbol]", doc.FingerprintInputs)
	}
	if cat0, ok := MisraCategoryForCompliance("T-M25-R17-7", "portable"); !ok || cat0 != "mandatory" {
		t.Fatalf("Tier 0 T-M25-R17-7 = (%q, %v), want (mandatory, true)", cat0, ok)
	}
	if cat1, ok := MisraCategoryForCompliance("T-M25-R17-7", "c89_lp64"); !ok || cat1 != "required" {
		t.Fatalf("Tier 1 T-M25-R17-7 = (%q, %v), want (required, true)", cat1, ok)
	}
	d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R17-7", File: "a.c", Line: 5, Message: "Discarded return value of 'foo' (t_u32)."}
	d2 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R17-7", File: "a.c", Line: 19, Message: "Discarded return value of 'foo' (t_u32)."}
	d3 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R17-7", File: "a.c", Line: 25, Message: "Discarded return value of 'bar' (r_status_t)."}
	if computeFingerprint(d1) != computeFingerprint(d2) {
		t.Fatalf("same callee on different lines should share fingerprint: %q vs %q", computeFingerprint(d1), computeFingerprint(d2))
	}
	if computeFingerprint(d1) == computeFingerprint(d3) {
		t.Fatalf("distinct callees should not share fingerprint: %q", computeFingerprint(d1))
	}
	// The same finding in C23 has a name of its own and is grouped alike (CP 9.16).
	c1, c2 := d1, d2
	c1.RuleID, c2.RuleID = "T-L1-RESULT-IGNORED", "T-L1-RESULT-IGNORED"
	c2.Message = "Discarded return value of 'foo' (unsigned int)."
	if computeFingerprint(c1) != computeFingerprint(c2) || computeFingerprint(c1) == computeFingerprint(d1) {
		t.Fatalf("C23: %q and %q, C17: %q", computeFingerprint(c1), computeFingerprint(c2), computeFingerprint(d1))
	}
	rep := Report{
		Phase: PhaseVerify,
		Diagnostics: []Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-M25-R17-7", Severity: "error", File: "a.c", Line: 8, Column: 5, Message: "Discarded return value of 'foo' (t_u32)."},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-17.7", Severity: "error", File: "a.c", Line: 8, Column: 5, Message: "Return value of non-void function discarded."},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-DIR-4.7", Severity: "error", File: "a.c", Line: 8, Column: 5, Message: "Unchecked error return."},
		},
	}
	SortAndDedupe(&rep)
	if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].RuleID != "T-M25-R17-7" {
		t.Fatalf("expected only T-M25-R17-7 after dedupe, got %+v", rep.Diagnostics)
	}
}

// TestR193RuleMetadataAndDedupe (CP 8.5) verifies T-M25-R19-3 guidelines,
// FixKindNone rationale, symbol-keyed fingerprinting, tier severity, and
// Cppcheck deduplication for Rule 19.3.
func TestR193RuleMetadataAndDedupe(t *testing.T) {
	doc, ok := LookupRule("T-M25-R19-3")
	if !ok {
		t.Fatal("T-M25-R19-3 not found in ruleRegistry")
	}
	if doc.FixKind != FixKindNone {
		t.Fatalf("T-M25-R19-3 FixKind = %q, want %q", doc.FixKind, FixKindNone)
	}
	if doc.NoMechanicalFix == "" {
		t.Fatal("T-M25-R19-3 missing NoMechanicalFix reason")
	}
	if len(doc.Guidelines) != 1 || doc.Guidelines[0] != "19.3" {
		t.Fatalf("T-M25-R19-3 Guidelines = %v, want [19.3]", doc.Guidelines)
	}
	if strings.Join(doc.FingerprintInputs, ",") != "rule,file,symbol" {
		t.Fatalf("T-M25-R19-3 FingerprintInputs = %v, want [rule file symbol]", doc.FingerprintInputs)
	}
	if cat0, ok := MisraCategoryForCompliance("T-M25-R19-3", "portable"); !ok || cat0 != "mandatory" {
		t.Fatalf("Tier 0 T-M25-R19-3 = (%q, %v), want (mandatory, true)", cat0, ok)
	}
	if cat1, ok := MisraCategoryForCompliance("T-M25-R19-3", "c89_lp64"); !ok || cat1 != "required" {
		t.Fatalf("Tier 1 T-M25-R19-3 = (%q, %v), want (required, true)", cat1, ok)
	}
	d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R19-3", File: "a.c", Line: 10, Message: "Union member read through inactive member in 'u': wrote 'as_u32', read 'as_i32'."}
	d2 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R19-3", File: "a.c", Line: 24, Message: "Union member read through inactive member in 'u': wrote 'as_i32', read 'as_u32'."}
	d3 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-M25-R19-3", File: "a.c", Line: 30, Message: "Union member read through inactive member in 'v.u': wrote 'as_u32', read 'as_i32'."}
	if computeFingerprint(d1) != computeFingerprint(d2) {
		t.Fatalf("same union object in one file should share fingerprint: %q vs %q", computeFingerprint(d1), computeFingerprint(d2))
	}
	if computeFingerprint(d1) == computeFingerprint(d3) {
		t.Fatalf("distinct union objects should not share fingerprint: %q", computeFingerprint(d1))
	}
	rep := Report{
		Phase: PhaseVerify,
		Diagnostics: []Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-M25-R19-3", Severity: "error", File: "a.c", Line: 12, Column: 12, Message: "Union member read through inactive member in 'u': wrote 'as_u32', read 'as_i32'."},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-19.3", Severity: "error", File: "a.c", Line: 12, Column: 12, Message: "Union member read without prior write."},
		},
	}
	SortAndDedupe(&rep)
	if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].RuleID != "T-M25-R19-3" {
		t.Fatalf("expected only T-M25-R19-3 after dedupe, got %+v", rep.Diagnostics)
	}
}

// TestTaggedUnionRuleMetadataAndSeverity (CP 8.6) verifies T-L1-TAGGED-UNION's
// Tartarus-own claim, C89..C23 dialect list, Rule 19.2 replacement metadata,
// symbol-keyed fingerprinting, and error severity preservation across Tier 0
// and C23 despite Rule 19.2 being Disapplied/Advisory in MISRA.
func TestTaggedUnionRuleMetadataAndSeverity(t *testing.T) {
	doc, ok := LookupRule("T-L1-TAGGED-UNION")
	if !ok {
		t.Fatal("T-L1-TAGGED-UNION not found in ruleRegistry")
	}
	if doc.Claim != ClaimTartarus {
		t.Fatalf("T-L1-TAGGED-UNION Claim = %q, want %q", doc.Claim, ClaimTartarus)
	}
	wantDialects := []string{"c89", "c99", "c11", "c17", "c23"}
	if strings.Join(doc.Dialects, ",") != strings.Join(wantDialects, ",") {
		t.Fatalf("T-L1-TAGGED-UNION Dialects = %v, want %v", doc.Dialects, wantDialects)
	}
	if len(doc.Guidelines) != 1 || doc.Guidelines[0] != "19.2" {
		t.Fatalf("T-L1-TAGGED-UNION Guidelines = %v, want [19.2]", doc.Guidelines)
	}
	if doc.FixKind != FixKindNone || doc.NoMechanicalFix == "" {
		t.Fatalf("T-L1-TAGGED-UNION FixKind=%q NoMechanicalFix=%q", doc.FixKind, doc.NoMechanicalFix)
	}
	if strings.Join(doc.FingerprintInputs, ",") != "rule,file,symbol" {
		t.Fatalf("T-L1-TAGGED-UNION FingerprintInputs = %v, want [rule file symbol]", doc.FingerprintInputs)
	}
	human := FormatRuleHuman(doc)
	if !strings.Contains(human, "19.2") || !strings.Contains(human, "Disapplied") {
		t.Fatalf("FormatRuleHuman(T-L1-TAGGED-UNION) should explain Rule 19.2 replacement:\n%s", human)
	}

	// Must remain severity "error" in Tier 0 (where 19.2 is Disapplied) and C23 (where 19.2 is Advisory).
	for _, compliance := range []string{"portable", "tier0", "c23_strict"} {
		ds := []Diagnostic{{RuleID: "T-L1-TAGGED-UNION", Severity: "error"}}
		ApplyComplianceSeverity(ds, compliance)
		if ds[0].Severity != "error" {
			t.Fatalf("compliance=%s: T-L1-TAGGED-UNION severity = %q, want error", compliance, ds[0].Severity)
		}
	}

	d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-L1-TAGGED-UNION", File: "a.c", Line: 10, Message: "Union payload member in 'v' read without an enclosing switch or if test on its tag."}
	d2 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-L1-TAGGED-UNION", File: "a.c", Line: 28, Message: "Union payload member store in 'v' is missing an accompanying tag store in the same block."}
	d3 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: "T-L1-TAGGED-UNION", File: "a.c", Line: 30, Message: "Untagged or standalone union 'bad_u' is forbidden in Tier 0; use a tagged-variant struct."}
	if computeFingerprint(d1) != computeFingerprint(d2) {
		t.Fatalf("same symbol in one file should share fingerprint: %q vs %q", computeFingerprint(d1), computeFingerprint(d2))
	}
	if computeFingerprint(d1) == computeFingerprint(d3) {
		t.Fatalf("distinct symbols should not share fingerprint: %q", computeFingerprint(d1))
	}
}

// TestR182AndR183RuleMetadata (CP 8.8) verifies T-M25-R18-2 and T-M25-R18-3
// registry metadata, FixKindNone rationale, Tier 0/1 severity promotion,
// encoding-independent prose, and line-independent fingerprinting.
func TestR182AndR183RuleMetadata(t *testing.T) {
	cases := []struct {
		id        string
		guideline string
		msg1      string
		msg2      string
	}{
		{
			id:        "T-M25-R18-2",
			guideline: "18.2",
			msg1:      "Pointer subtraction between distinct objects 'b' and 'a'.",
			msg2:      "Pointer subtraction cannot be proved within one array (unknown provenance: parameter 'a' and parameter 'b').",
		},
		{
			id:        "T-M25-R18-3",
			guideline: "18.3",
			msg1:      "Pointer relational comparison '<' cannot be proved within one object (unknown provenance: parameter 'a' and parameter 'b').",
			msg2:      "Pointer relational comparison '>=' between distinct objects 'b' and 'a'.",
		},
	}
	for _, tc := range cases {
		doc, ok := LookupRule(tc.id)
		if !ok {
			t.Fatalf("%s not found in ruleRegistry", tc.id)
		}
		if err := CheckAgentNative(doc); err != nil {
			t.Fatalf("%s failed CheckAgentNative: %v", tc.id, err)
		}
		if doc.FixKind != FixKindNone || doc.NoMechanicalFix == "" {
			t.Fatalf("%s FixKind=%q NoMechanicalFix=%q", tc.id, doc.FixKind, doc.NoMechanicalFix)
		}
		if !strings.Contains(strings.ToLower(doc.NoMechanicalFix), "indic") {
			t.Fatalf("%s NoMechanicalFix should explain index replacement: %q", tc.id, doc.NoMechanicalFix)
		}
		if len(doc.Guidelines) != 1 || doc.Guidelines[0] != tc.guideline {
			t.Fatalf("%s Guidelines = %v, want [%s]", tc.id, doc.Guidelines, tc.guideline)
		}
		if doc.Claim != ClaimMisra {
			t.Fatalf("%s Claim = %q, want %q", tc.id, doc.Claim, ClaimMisra)
		}
		if cat0, ok := MisraCategoryForCompliance(tc.id, "portable"); !ok || cat0 != "mandatory" {
			t.Fatalf("Tier 0 %s = (%q, %v), want (mandatory, true)", tc.id, cat0, ok)
		}
		if cat1, ok := MisraCategoryForCompliance(tc.id, "c89_lp64"); !ok || cat1 != "required" {
			t.Fatalf("Tier 1 %s = (%q, %v), want (required, true)", tc.id, cat1, ok)
		}
		d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: tc.id, File: "a.c", Line: 7, Message: tc.msg1}
		d1Moved := Diagnostic{Gate: "L1-tartarus-lint", RuleID: tc.id, File: "a.c", Line: 21, Message: tc.msg1}
		d2 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: tc.id, File: "a.c", Line: 7, Message: tc.msg2}
		if computeFingerprint(d1) != computeFingerprint(d1Moved) {
			t.Fatalf("%s fingerprint changed across line move", tc.id)
		}
		if computeFingerprint(d1) == computeFingerprint(d2) {
			t.Fatalf("%s distinct messages unexpectedly collided", tc.id)
		}
	}
}

// TestR186RuleMetadata (CP 8.9) verifies T-M25-R18-6 registry metadata,
// FixKindNone rationale, Tier 0/1 severity promotion, encoding-independent
// prose, and line-independent fingerprinting across escape routes.
func TestR186RuleMetadata(t *testing.T) {
	const id = "T-M25-R18-6"
	doc, ok := LookupRule(id)
	if !ok {
		t.Fatalf("%s not found in ruleRegistry", id)
	}
	if err := CheckAgentNative(doc); err != nil {
		t.Fatalf("%s failed CheckAgentNative: %v", id, err)
	}
	if doc.FixKind != FixKindNone || doc.NoMechanicalFix == "" {
		t.Fatalf("%s FixKind=%q NoMechanicalFix=%q", id, doc.FixKind, doc.NoMechanicalFix)
	}
	if !strings.Contains(strings.ToLower(doc.Hint), "caller-supplied storage") ||
		!strings.Contains(strings.ToLower(doc.Hint), "index/handle") {
		t.Fatalf("%s Hint should recommend caller-supplied storage or index/handle: %q", id, doc.Hint)
	}
	prose := doc.Summary + " " + doc.Rationale + " " + doc.Hint + " " + doc.Example + " " + doc.NoMechanicalFix
	for _, forbidden := range []string{"ReturnStmt", "DeclRefExpr", "VarDecl", "CompoundStmt", "MemberExpr", "BinaryOperator", "libclang", "clang::"} {
		if strings.Contains(prose, forbidden) {
			t.Fatalf("%s prose must remain encoding-independent (found %q): %q", id, forbidden, prose)
		}
	}
	if len(doc.Guidelines) != 1 || doc.Guidelines[0] != "18.6" {
		t.Fatalf("%s Guidelines = %v, want [18.6]", id, doc.Guidelines)
	}
	if doc.Claim != ClaimMisra {
		t.Fatalf("%s Claim = %q, want %q", id, doc.Claim, ClaimMisra)
	}
	if cat0, ok := MisraCategoryForCompliance(id, "portable"); !ok || cat0 != "mandatory" {
		t.Fatalf("Tier 0 %s = (%q, %v), want (mandatory, true)", id, cat0, ok)
	}
	if cat1, ok := MisraCategoryForCompliance(id, "c89_lp64"); !ok || cat1 != "required" {
		t.Fatalf("Tier 1 %s = (%q, %v), want (required, true)", id, cat1, ok)
	}
	msgRet := "Address of automatic object 'local' escapes function via return."
	msgOut := "Address of automatic object 'local' escapes through parameter 'out'."
	d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "r18_6.c", Line: 8, Message: msgRet}
	d1Moved := Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "r18_6.c", Line: 22, Message: msgRet}
	d2 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "r18_6.c", Line: 8, Message: msgOut}
	if computeFingerprint(d1) != computeFingerprint(d1Moved) {
		t.Fatalf("%s fingerprint changed across line move", id)
	}
	if computeFingerprint(d1) == computeFingerprint(d2) {
		t.Fatalf("%s distinct escape routes unexpectedly collided", id)
	}
}

// TestD415RuleMetadata (CP 8.10) verifies T-M25-D4-15 registry metadata,
// FixKindNone rationale, Tier 0/1 category promotion for Directive 4.15,
// encoding-independent prose, and line-independent fingerprinting across
// division, domain-call, and float-to-integer routes.
func TestD415RuleMetadata(t *testing.T) {
	const id = "T-M25-D4-15"
	doc, ok := LookupRule(id)
	if !ok {
		t.Fatalf("%s not found in ruleRegistry", id)
	}
	if err := CheckAgentNative(doc); err != nil {
		t.Fatalf("%s failed CheckAgentNative: %v", id, err)
	}
	if doc.FixKind != FixKindNone || doc.NoMechanicalFix == "" {
		t.Fatalf("%s FixKind=%q NoMechanicalFix=%q", id, doc.FixKind, doc.NoMechanicalFix)
	}
	if !strings.Contains(strings.ToLower(doc.NoMechanicalFix), "guard") {
		t.Fatalf("%s NoMechanicalFix should explain guard value choice: %q", id, doc.NoMechanicalFix)
	}
	hint := strings.ToLower(doc.Hint)
	if !strings.Contains(hint, "guard") || !strings.Contains(hint, "divisor") {
		t.Fatalf("%s Hint should recommend guarding divisor/domain/bounds: %q", id, doc.Hint)
	}
	prose := doc.Summary + " " + doc.Rationale + " " + doc.Hint + " " + doc.Example + " " + doc.NoMechanicalFix
	for _, forbidden := range []string{"ReturnStmt", "DeclRefExpr", "VarDecl", "CompoundStmt", "MemberExpr", "BinaryOperator", "CallExpr", "CastExpr", "CK_FloatingToIntegral", "QualType", "SourceLocation", "APValue", "Decl)", "Stmt)", "libclang", "clang::"} {
		if strings.Contains(prose, forbidden) {
			t.Fatalf("%s prose must remain encoding-independent (found %q): %q", id, forbidden, prose)
		}
	}
	if len(doc.Guidelines) != 1 || doc.Guidelines[0] != "Dir 4.15" {
		t.Fatalf("%s Guidelines = %v, want [Dir 4.15]", id, doc.Guidelines)
	}
	if doc.Claim != ClaimMisra {
		t.Fatalf("%s Claim = %q, want %q", id, doc.Claim, ClaimMisra)
	}
	// Dir 4.15 is Required in MISRA C:2025 -> mandatory in Tier 0, required in Tier 1.
	if cat0, ok := MisraCategoryForCompliance(id, "portable"); !ok || cat0 != "mandatory" {
		t.Fatalf("Tier 0 %s = (%q, %v), want (mandatory, true)", id, cat0, ok)
	}
	if cat1, ok := MisraCategoryForCompliance(id, "c89_lp64"); !ok || cat1 != "required" {
		t.Fatalf("Tier 1 %s = (%q, %v), want (required, true)", id, cat1, ok)
	}
	msgDiv := "Floating-point division without a dominating non-zero divisor guard (Dir 4.15)."
	msgDom := "Call to 'sqrt' without a dominating domain guard on its argument (Dir 4.15)."
	msgCast := "Floating-point value converted to an integer without a dominating range guard (Dir 4.15)."
	d1 := Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "d4_15.c", Line: 8, Message: msgDiv}
	d1Moved := Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "d4_15.c", Line: 24, Message: msgDiv}
	if computeFingerprint(d1) != computeFingerprint(d1Moved) {
		t.Fatalf("%s fingerprint changed across line move", id)
	}
	for _, other := range []string{msgDom, msgCast} {
		if computeFingerprint(d1) == computeFingerprint(Diagnostic{Gate: "L1-tartarus-lint", RuleID: id, File: "d4_15.c", Line: 8, Message: other}) {
			t.Fatalf("%s distinct boundary routes unexpectedly collided: %q", id, other)
		}
	}
}

// TestSizeofParameterIsMandatoryInEveryTier (CP 8.33): Rule 12.5 is Mandatory
// in MISRA C:2025, so no C tier lowers it.
func TestSizeofParameterIsMandatoryInEveryTier(t *testing.T) {
	for _, c := range []string{"portable", "c89_lp64", "c99_strict", "c11_strict", "c17_strict", "gnu99_linux",
		"gnu11_linux", "gnu17_linux", "gnu11_kernel"} {
		if cat, ok := MisraCategoryForCompliance("T-M25-R12-5", c); !ok || cat != "mandatory" {
			t.Errorf("%s: Rule 12.5 category = (%q, %v), want (mandatory, true)", c, cat, ok)
		}
	}
}

func TestLintRelatedIdentifier(t *testing.T) {
	ds, err := ParseTartarusLintJSON("L1-tartarus-lint", `[{
		"rule_id":"T-M25-D4-5","file":"b.c","line":7,"column":8,
		"related":[{"file":"a.h","line":3,"column":9,"message":"First spelling: total"}]
	}]`)
	want := Location{File: "a.h", Line: 3, Column: 9, Message: "First spelling: total"}
	if err != nil || len(ds) != 1 || len(ds[0].Related) != 1 || ds[0].Related[0] != want {
		t.Fatalf("first identifier location lost: %+v, %v", ds, err)
	}
}

// TestNoFnMacroDir49Scope (CP 8.15): T-L1-NO-FN-MACRO is Tartarus policy on
// every dialect, C23 and C++ included, while its Dir 4.9 claim stops at C17;
// registering the Advisory directive never downgrades the ban, so a
// function-like macro stays an error on every compliance tier.
func TestNoFnMacroDir49Scope(t *testing.T) {
	doc, ok := LookupRule("T-L1-NO-FN-MACRO")
	if !ok {
		t.Fatal("T-L1-NO-FN-MACRO not registered")
	}
	// The dynamic T-MISRA-<n> family records its claim scope too.
	if m, ok := LookupRule("T-MISRA-DIR-4.9"); !ok || CheckDialectTag(m) != nil {
		t.Fatalf("dynamic T-MISRA-DIR-4.9 doc invalid: %+v", m)
	}
	if doc.Claim != ClaimTartarus || !slices.Contains(doc.Dialects, "c23") || !slices.Contains(doc.Dialects, "cxx17") {
		t.Fatalf("macro ban must stay a tartarus claim on every dialect: %+v", doc)
	}
	if !slices.Equal(doc.Guidelines, []string{"Dir 4.9"}) || !slices.Equal(doc.GuidelineDialects, dialectsMisraC) || !doc.OwnSeverity {
		t.Fatalf("Dir 4.9 claim scope not recorded: %+v", doc)
	}
	for _, c := range []string{"portable", "c89_lp64", "c99_strict", "c11_strict", "c17_strict", "gnu99_linux",
		"gnu11_linux", "gnu17_linux", "gnu11_kernel", "c23_strict", "cxx17_strict", "cxx20_strict", "cxx23_strict",
		"gnu++17_linux", "gnu++20_linux", "gnu++23_linux"} {
		ds := []Diagnostic{{RuleID: "T-L1-NO-FN-MACRO", Severity: "error"}}
		ApplyComplianceSeverity(ds, c)
		if ds[0].Severity != "error" {
			t.Errorf("%s: function-like macro severity %q, want error", c, ds[0].Severity)
		}
	}
	if cat, ok := MisraCategoryForCompliance("T-L1-NO-FN-MACRO", "c99_strict"); !ok || cat != "advisory" {
		t.Errorf("c99_strict Dir 4.9 category = %q %v, want advisory", cat, ok)
	}
}

func TestThreadCreateScope(t *testing.T) {
	const id = "T-L1-THREAD-CREATE"
	d, ok := LookupRule(id)
	if !ok || d.Claim != ClaimTartarus || !d.OwnSeverity ||
		!slices.Equal(d.Dialects, []string{"c89", "c99", "c11", "c17", "c23"}) ||
		!slices.Equal(d.Guidelines, []string{"Dir 5.3"}) ||
		!slices.Equal(d.GuidelineDialects, dialectsMisraC11) {
		t.Fatalf("unexpected thread creation metadata: %+v", d)
	}
	for _, severity := range []string{"error", "info"} {
		ds := []Diagnostic{{RuleID: id, Severity: severity}}
		ApplyComplianceSeverity(ds, "c11_strict")
		if ds[0].Severity != severity {
			t.Fatalf("severity = %q, want %q", ds[0].Severity, severity)
		}
	}
}

// TestFeatureMacroRuleAndFingerprint (CP 8.44, Q39b): T-L0-FEATURE-MACRO is
// registered at L0 with capability-probe guidance, FixKind none, and
// rule/file/symbol fingerprinting.
func TestFeatureMacroRuleAndFingerprint(t *testing.T) {
	doc, ok := LookupRule("T-L0-FEATURE-MACRO")
	if !ok {
		t.Fatal("T-L0-FEATURE-MACRO missing from registry")
	}
	if doc.Layer != "L0" || doc.FixKind != FixKindNone || !slices.Equal(doc.FingerprintInputs, []string{"rule", "file", "symbol"}) {
		t.Fatalf("unexpected T-L0-FEATURE-MACRO metadata: %+v", doc)
	}
	if !strings.Contains(strings.ToLower(doc.Hint), "probe") || !strings.Contains(strings.ToLower(doc.NoMechanicalFix), "probe") {
		t.Fatalf("T-L0-FEATURE-MACRO hint/reason must point at the capability probe: %+v", doc)
	}
	ds := []Diagnostic{
		{
			Gate:    "L0-manifest",
			RuleID:  "T-L0-FEATURE-MACRO",
			File:    "tartarus.json",
			Message: "feature-test macro '_POSIX_C_SOURCE' is forbidden in Tier 0 manifest defines: capabilities must come from the lane qualification probe",
		},
		{
			Gate:    "triage-compdb",
			RuleID:  "T-L0-FEATURE-MACRO",
			File:    "tartarus.json",
			Message: "feature-test macro '_POSIX_C_SOURCE' is forbidden in Tier 0 legacy_oracle.cflags: capabilities must come from the lane qualification probe",
		},
		{
			Gate:    "L0-manifest",
			RuleID:  "T-L0-FEATURE-MACRO",
			File:    "tartarus.json",
			Message: "feature-test macro '_GNU_SOURCE' is forbidden in Tier 0 manifest defines: capabilities must come from the lane qualification probe",
		},
	}
	FingerprintAll(ds)
	if ds[0].Fingerprint == "" || ds[0].Fingerprint != ds[1].Fingerprint {
		t.Fatalf("same rule/file/symbol must share fingerprint: %q vs %q", ds[0].Fingerprint, ds[1].Fingerprint)
	}
	if ds[0].Fingerprint == ds[2].Fingerprint {
		t.Fatalf("different feature-test macros must have distinct fingerprints: %q", ds[0].Fingerprint)
	}
}
