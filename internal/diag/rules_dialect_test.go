package diag

import (
	"strings"
	"testing"
)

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
