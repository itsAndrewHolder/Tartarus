package diag

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// legacyCppcheckID builds a Cppcheck MISRA addon ID for tests; only this file
// and misra_map.go spell the addon's legacy prefix.
func legacyCppcheckID(num string) string {
	return cppcheckLegacyPrefix + num
}

// TestRekeyLegacyIDs (CP 2.8): addon IDs come out with MISRA C:2025 numbers;
// non-C90 guidelines are dropped.
func TestRekeyLegacyIDs(t *testing.T) {
	for in, want := range map[string]string{
		"11.7": "T-MISRA-11.4", "17.6": "T-MISRA-17.5", "21.1": "T-MISRA-20.15",
		"21.2": "T-MISRA-5.10", "1.2": "T-MISRA-DIR-1.2", "10.8": "T-MISRA-10.8", "17.2": "T-MISRA-17.2",
	} {
		if got, _, _ := TranslateCppcheckID(legacyCppcheckID(in), "msg"); got != want {
			t.Errorf("addon %s -> %s, want %s", in, got, want)
		}
	}
	for _, in := range []string{"9.4", "18.8"} {
		if _, ok := legacyToC2025(legacyCppcheckID(in)); ok {
			t.Errorf("addon %s must not apply to C90", in)
		}
		if !IsSuppressedMisraID(legacyCppcheckID(in)) {
			t.Errorf("addon %s findings must be dropped", in)
		}
	}
	// The policy list (CP 2.11 owns it) is unchanged in effect.
	for _, in := range []string{"15.5", "15.1", "8.7", "1.1", "1.2"} {
		if !IsSuppressedMisraID(legacyCppcheckID(in)) {
			t.Errorf("addon %s must stay suppressed", in)
		}
	}
	for _, in := range []string{"8.4", "10.3", "11.7", "17.2"} {
		if IsSuppressedMisraID(legacyCppcheckID(in)) {
			t.Errorf("addon %s must not be suppressed", in)
		}
	}
	if IsSuppressedMisraID("variableScope") {
		t.Error("non-MISRA ids are never suppressed by this list")
	}
	if _, ok := legacyToC2025("misra-config"); ok {
		t.Error("misra-config is not a guideline")
	}
	// Explain resolves 2025 ids and old addon-numbered ids alike.
	for in, want := range map[string]string{"T-MISRA-11.4": "T-MISRA-11.4", "T-MISRA-11.7": "T-MISRA-11.4", "T-MISRA-DIR-1.2": "T-MISRA-DIR-1.2"} {
		if doc, ok := LookupRule(in); !ok || doc.ID != want {
			t.Errorf("LookupRule(%s) = %q, %v; want %s", in, doc.ID, ok, want)
		}
	}
	// Every map entry is keyed by its own 2025 number.
	for k, tr := range cppcheckLegacyInputs {
		if tr.RuleID != misraOutputID(k) {
			t.Errorf("entry %s carries %s", k, tr.RuleID)
		}
	}
}

// TestNoC2012InUserFacingText (CP 2.8): outside the adapter and its test, no
// Go source and no registered rule text mentions 2012.
func TestNoC2012InUserFacingText(t *testing.T) {
	root := filepath.Join("..", "..")
	re := regexp.MustCompile(`2012`)
	for _, dir := range []string{"internal", "cmd"} {
		_ = filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.Contains(filepath.Base(p), "misra_map") {
				return nil
			}
			b, rerr := os.ReadFile(p)
			if rerr == nil && re.Match(b) {
				t.Errorf("%s mentions 2012", p)
			}
			return nil
		})
	}
	for _, r := range AllRules() {
		for _, f := range []string{r.ID, r.Summary, r.Rationale, r.Hint, r.Example, r.NoMechanicalFix} {
			if re.MatchString(f) {
				t.Errorf("rule %s text mentions 2012: %q", r.ID, f)
			}
		}
	}
	for _, n := range []string{"11.7", "10.8", "99.9", "9.4", "18.8"} {
		id, desc, hint := TranslateCppcheckID(legacyCppcheckID(n), "m")
		if re.MatchString(id + desc + hint) {
			t.Errorf("translated addon %s output mentions 2012: %s %s %s", n, id, desc, hint)
		}
	}
}
