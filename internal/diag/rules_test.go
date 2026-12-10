package diag

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEveryRegisteredRuleHasHintAndExplain(t *testing.T) {
	// 1. Every statically registered RuleDoc must be complete.
	for _, doc := range AllRules() {
		if doc.ID == "" || doc.Layer == "" || doc.Summary == "" ||
			doc.Rationale == "" || doc.Hint == "" || doc.Example == "" {
			t.Fatalf("incomplete RuleDoc in registry: %+v", doc)
		}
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
	rep.SortAndDedupe()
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
	docs := AllRules()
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
	for _, rule := range []string{"T-L1-PROVENANCE-STAMP", "T-L1-ASSERT-FORM"} {
		if doc, _ := LookupRule(rule); doc.FixKind != FixKindMachine {
			t.Errorf("%s must have a machine fix producer", rule)
		}
	}
	if machine != 2 {
		t.Errorf("%d machine-fix rules, want 2 with producers", machine)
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
