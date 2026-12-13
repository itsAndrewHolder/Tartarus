package diag

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func firstRulesDocLineDiff(a, b string) string {
	la := strings.Split(a, "\n")
	lb := strings.Split(b, "\n")
	n := len(la)
	if len(lb) > n {
		n = len(lb)
	}
	for i := 0; i < n; i++ {
		var sa, sb string
		if i < len(la) {
			sa = la[i]
		}
		if i < len(lb) {
			sb = lb[i]
		}
		if sa != sb {
			return "line " + strconv.Itoa(i+1) + ":\n  have: " + sa + "\n  want: " + sb
		}
	}
	return "files differ"
}

// TestRulesMDInSync verifies that docs/rules.md matches internal/diag/rules.go
// (ruleRegistry) and contains no copyrighted MISRA text (CP 7.19i, Rev 8.3 Q17).
// Set TARTARUS_UPDATE_RULES_MD=1 (via scripts/gen-rules-md.sh) to regenerate.
func TestRulesMDInSync(t *testing.T) {
	body, err := RenderRulesMarkdown(AllRules())
	if err != nil {
		t.Fatalf("RenderRulesMarkdown: %v", err)
	}

	// Hard guard: zero copyrighted MISRA prose or local MISRA notes in generated docs.
	if strings.Contains(body, MisraLocalBlockTitle) {
		t.Fatalf("generated docs/rules.md body must not contain local MISRA notes block")
	}
	deny := loadPersonaDeny(t)
	words := strings.Fields(normalizePersonaText(body))
	for i := 0; i+6 <= len(words); i++ {
		w := words[i : i+6]
		if deny[personaHash6(w)] {
			t.Fatalf("generated docs/rules.md matches MISRA headline deny list window: %q", strings.Join(w, " "))
		}
	}

	rulesPath := filepath.Join("..", "..", "docs", "rules.md")
	curBytes, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatalf("read %s: %v", rulesPath, err)
	}
	cur := string(curBytes)
	want, err := UpdateMarkedSection(cur, RulesDocBeginMarker, RulesDocEndMarker, body)
	if err != nil {
		t.Fatalf("update markers in %s: %v", rulesPath, err)
	}

	// Check the full document (including human preamble) against MISRA deny list.
	fullWords := strings.Fields(normalizePersonaText(want))
	for i := 0; i+6 <= len(fullWords); i++ {
		w := fullWords[i : i+6]
		if deny[personaHash6(w)] {
			t.Fatalf("docs/rules.md matches MISRA headline deny list window: %q", strings.Join(w, " "))
		}
	}

	if os.Getenv("TARTARUS_UPDATE_RULES_MD") == "1" {
		if cur != want {
			tmp, err := os.CreateTemp(filepath.Dir(rulesPath), ".rules.md.tmp.*")
			if err != nil {
				t.Fatalf("create temp file: %v", err)
			}
			tmpPath := tmp.Name()
			if _, err := tmp.WriteString(want); err != nil {
				_ = tmp.Close()
				_ = os.Remove(tmpPath)
				t.Fatalf("write temp file: %v", err)
			}
			if err := tmp.Close(); err != nil {
				_ = os.Remove(tmpPath)
				t.Fatalf("close temp file: %v", err)
			}
			if err := os.Rename(tmpPath, rulesPath); err != nil {
				_ = os.Remove(tmpPath)
				t.Fatalf("rename temp file: %v", err)
			}
		}
		return
	}

	if cur != want {
		t.Fatalf("docs/rules.md is out of sync with internal/diag/rules.go (%s)\nRun scripts/gen-rules-md.sh to regenerate.", firstRulesDocLineDiff(cur, want))
	}
}

func TestRulesMDDriftDetected(t *testing.T) {
	body, err := RenderRulesMarkdown(AllRules())
	if err != nil {
		t.Fatalf("RenderRulesMarkdown: %v", err)
	}
	base := "# Rules\n\n" + RulesDocBeginMarker + "\nstale\n" + RulesDocEndMarker + "\n\nTail.\n"
	updated, err := UpdateMarkedSection(base, RulesDocBeginMarker, RulesDocEndMarker, body)
	if err != nil {
		t.Fatalf("UpdateMarkedSection: %v", err)
	}
	if !strings.HasPrefix(updated, "# Rules\n\n") || !strings.HasSuffix(updated, "\n\nTail.\n") {
		t.Fatalf("content outside markers was altered")
	}
	tampered := strings.Replace(updated, "`T-L0-MANIFEST`", "`T-L0-MANIFEST-EDITED`", 1)
	if tampered == updated {
		t.Fatalf("failed to seed hand edit inside generated section")
	}
	regenerated, err := UpdateMarkedSection(tampered, RulesDocBeginMarker, RulesDocEndMarker, body)
	if err != nil {
		t.Fatalf("UpdateMarkedSection(tampered): %v", err)
	}
	if tampered == regenerated {
		t.Fatalf("seeded hand edit was not detected as drift")
	}
	if _, err := UpdateMarkedSection("no markers", RulesDocBeginMarker, RulesDocEndMarker, body); err == nil {
		t.Fatalf("expected error on missing markers")
	}
	dup := RulesDocBeginMarker + "\n" + RulesDocBeginMarker + "\n" + RulesDocEndMarker
	if _, err := UpdateMarkedSection(dup, RulesDocBeginMarker, RulesDocEndMarker, body); err == nil {
		t.Fatalf("expected error on duplicate begin marker")
	}
}

// TestNegativeFixturesReadmeRulesResolve ensures the hand-kept fixture index
// in testdata/negative/README.md never drifts onto nonexistent rule IDs.
func TestNegativeFixturesReadmeRulesResolve(t *testing.T) {
	p := filepath.Join("..", "..", "testdata", "negative", "README.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	re := regexp.MustCompile("`(T-[A-Z0-9][A-Z0-9_.-]+)`")
	matches := re.FindAllStringSubmatch(string(b), -1)
	if len(matches) == 0 {
		t.Fatalf("expected T-* rule IDs in %s", p)
	}
	seen := map[string]bool{}
	for _, m := range matches {
		id := m[1]
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := LookupRule(id); !ok {
			t.Errorf("testdata/negative/README.md names unknown rule ID %q (not resolved by diag.LookupRule)", id)
		}
	}
}
