package misra

import (
	"bytes"
	"encoding/json"
	"regexp"
	"testing"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

var cweIDRe = regexp.MustCompile(`^CWE-[1-9][0-9]*$`)

// TestCWEPairsNumbersOnly (CP 8.17): every entry of docs/misra/c2025-cwe.json
// has exactly the keys guideline and cwe, so no prose from the licensed
// Addendum can slip in, and every value is a number-shaped id.
func TestCWEPairsNumbersOnly(t *testing.T) {
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal(misradoc.C2025CWE, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("docs/misra/c2025-cwe.json is empty")
	}
	for i, e := range raw {
		if len(e) != 2 {
			t.Errorf("entry %d has %d keys, want exactly guideline and cwe", i, len(e))
		}
		for k := range e {
			if k != "guideline" && k != "cwe" {
				t.Errorf("entry %d has key %q; only guideline and cwe are allowed", i, k)
			}
		}
	}
	// A strict decode must also reject an extra key (the loader's guard).
	bad := []byte(`[{"guideline":"Rule 9.1","cwe":["CWE-824"],"note":"x"}]`)
	dec := json.NewDecoder(bytes.NewReader(bad))
	dec.DisallowUnknownFields()
	var rows []GuidelineCWE
	if err := dec.Decode(&rows); err == nil {
		t.Error("a strict decode accepted an extra key")
	}
}

// TestCWEPairsKnownC90Guidelines (CP 8.17): every guideline is a known C90
// guideline of the facts table, every CWE value matches ^CWE-[0-9]+$, ids are
// unique per guideline, and guidelines are listed once.
func TestCWEPairsKnownC90Guidelines(t *testing.T) {
	rows, err := LoadGuidelineCWE()
	if err != nil {
		t.Fatal(err)
	}
	tb, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	pairs := 0
	for _, r := range rows {
		g, ok := tb.Lookup(r.Guideline)
		if !ok {
			t.Errorf("%s: not a guideline of the facts table", r.Guideline)
			continue
		}
		if !g.AppliesTo.C90 {
			t.Errorf("%s: not a C90 guideline", r.Guideline)
		}
		if seen[r.Guideline] {
			t.Errorf("%s: listed twice", r.Guideline)
		}
		seen[r.Guideline] = true
		if len(r.CWE) == 0 {
			t.Errorf("%s: no CWE ids", r.Guideline)
		}
		ids := map[string]bool{}
		for _, c := range r.CWE {
			if !cweIDRe.MatchString(c) {
				t.Errorf("%s: %q is not a CWE id", r.Guideline, c)
			}
			if ids[c] {
				t.Errorf("%s: %s listed twice", r.Guideline, c)
			}
			ids[c] = true
			pairs++
		}
	}
	t.Logf("%d guidelines, %d guideline/CWE pairs", len(rows), pairs)
}

// TestCWEForShortForms: RuleDoc guidelines use "17.7" and "Dir 4.7".
func TestCWEForShortForms(t *testing.T) {
	if len(CWEFor("22.2")) == 0 || len(CWEFor("Rule 22.2")) == 0 {
		t.Error("Rule 22.2 should carry Addendum 5 CWE ids in both spellings")
	}
	if len(CWEFor("Dir 4.1")) == 0 {
		t.Error("Dir 4.1 should carry Addendum 5 CWE ids")
	}
	if got := CWEFor("17.7"); len(got) != 0 {
		t.Errorf("Rule 17.7 carries %v; the Addendum maps none", got)
	}
}
