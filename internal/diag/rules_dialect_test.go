package diag

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestRuleDialectsMatchLint (CP 9.19): a rule of ours says the same dialects in
// the registry, which docs/rules.md and the guides are made from, as in the
// table that the lint runs from. T-L1-RESOURCE-UNDECLARED claimed C++ and had
// never run there.
func TestRuleDialectsMatchLint(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "tools", "tartarus-lint", "src", "checks_misra25.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, found := strings.Cut(string(raw), "static const Misra25Rule kMisra25Rules[] = {")
	table, _, ended := strings.Cut(table, "\n};")
	if !found || !ended {
		t.Fatal("no table of rules in checks_misra25.cpp")
	}
	row := regexp.MustCompile(`(?s)"(T-[A-Z0-9-]+)",\s*"[^"]*",\s*Misra25Rule::SCOPE_\w+,\s*Misra25Rule::CLAIM_TARTARUS,\s*\{([^}]*)nullptr\}`)
	seen := 0
	for _, m := range row.FindAllStringSubmatch(table, -1) {
		if strings.HasPrefix(m[1], "T-L1-SELFTEST-") {
			continue
		}
		seen++
		var runs []string
		for _, d := range strings.Split(m[2], ",") {
			if d = strings.Trim(d, " \n\""); d != "" {
				runs = append(runs, d)
			}
		}
		doc, ok := LookupRule(m[1])
		if !ok {
			t.Errorf("%s: a row of the lint, and not in the registry", m[1])
		} else if !slices.Equal(doc.Dialects, runs) {
			t.Errorf("%s: the registry says %v, the lint runs it in %v", m[1], doc.Dialects, runs)
		}
	}
	if all := strings.Count(table, "Misra25Rule::CLAIM_TARTARUS,") - 2; seen != all { // the selftest and the end mark
		t.Errorf("read %d of %d rows", seen, all)
	}
}

func TestRuleTextDialectNeutral(t *testing.T) {
	checked := []string{
		"T-L0-HEADER-C89",
		"T-L0-HEADER-POLYGLOT",
		"T-GCC",
		"T-GCC-ERROR",
		"T-CLANG-ERROR",
		"T-L1-PUBLIC-DOC",
	}
	for _, id := range checked {
		doc, ok := LookupRule(id)
		if !ok {
			t.Fatalf("rule %q not found in registry", id)
		}
		if strings.Contains(doc.Summary, "C89") || strings.Contains(doc.Summary, "-std=c89") {
			t.Errorf("rule %q Summary still hard-codes C89: %q", id, doc.Summary)
		}
		if strings.Contains(doc.Rationale, "-std=c89") {
			t.Errorf("rule %q Rationale still hard-codes -std=c89: %q", id, doc.Rationale)
		}
		if strings.Contains(doc.Hint, "C89") || strings.Contains(doc.Hint, "-std=c89") {
			t.Errorf("rule %q Hint still hard-codes C89: %q", id, doc.Hint)
		}
	}
}
