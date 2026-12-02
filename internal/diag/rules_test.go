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
