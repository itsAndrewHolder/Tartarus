package misra

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

func load(t *testing.T) *Table {
	t.Helper()
	tb, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

type counts map[string]int

func count(gs []Guideline, key func(Guideline) string) counts {
	c := counts{}
	for _, g := range gs {
		c[key(g)]++
	}
	return c
}

func filter(gs []Guideline, keep func(Guideline) bool) []Guideline {
	var out []Guideline
	for _, g := range gs {
		if keep(g) {
			out = append(out, g)
		}
	}
	return out
}

func want(t *testing.T, what string, got, exp int) {
	t.Helper()
	if got != exp {
		t.Errorf("%s = %d, want %d (pinned from the licensed copy; do not adjust, ask Andrew)", what, got, exp)
	}
}

// TestTableTotals pins every CP 2.5 total.
func TestTableTotals(t *testing.T) {
	tb := load(t)
	gs := tb.Guidelines
	kind := func(g Guideline) string { return g.Kind }
	cat := func(g Guideline) string { return g.Category }

	want(t, "active guidelines", len(gs), 223)
	k := count(gs, kind)
	want(t, "directives", k["directive"], 22)
	want(t, "rules", k["rule"], 201)
	c := count(gs, cat)
	want(t, "mandatory", c["mandatory"], 22)
	want(t, "required", c["required"], 154)
	want(t, "advisory", c["advisory"], 46)
	want(t, "disapplied", c["disapplied"], 1)

	c90 := filter(gs, func(g Guideline) bool { return g.AppliesTo.C90 })
	want(t, "C90 guidelines", len(c90), 173)
	k90 := count(c90, kind)
	want(t, "C90 directives", k90["directive"], 19)
	want(t, "C90 rules", k90["rule"], 154)
	c90c := count(c90, cat)
	want(t, "C90 mandatory", c90c["mandatory"], 14)
	want(t, "C90 required", c90c["required"], 120)
	want(t, "C90 advisory", c90c["advisory"], 38)
	want(t, "C90 disapplied", c90c["disapplied"], 1)
	want(t, "C99/C11-only", len(gs)-len(c90), 50)

	r90 := filter(c90, func(g Guideline) bool { return g.Kind == "rule" })
	d := count(r90, func(g Guideline) string { return g.Decidability })
	want(t, "C90 decidable rules", d["decidable"], 118)
	want(t, "C90 undecidable rules", d["undecidable"], 36)
	s := count(r90, func(g Guideline) string { return g.Scope })
	want(t, "C90 single-TU rules", s["single-tu"], 104)
	want(t, "C90 system rules", s["system"], 50)

	want(t, "withdrawn", len(tb.Withdrawn), 5)
	for id, succ := range map[string]string{
		"Rule 1.2": "Dir 1.2", "Rule 11.7": "Rule 11.4", "Rule 17.6": "Rule 17.5",
		"Rule 21.1": "Rule 20.15", "Rule 21.2": "Rule 5.10",
	} {
		if got, ok := tb.Successor(id); !ok || got != succ {
			t.Errorf("Successor(%s) = %q, %v; want %q", id, got, ok, succ)
		}
		if _, ok := tb.Lookup(id); ok {
			t.Errorf("%s is withdrawn but listed as active", id)
		}
		if _, ok := tb.Lookup(succ); !ok {
			t.Errorf("successor %s of %s is not an active guideline", succ, id)
		}
	}
}

// TestTableFields: only the listed fields, valid enums, summaries <= 15 words.
func TestTableFields(t *testing.T) {
	tb := load(t)
	idRe := regexp.MustCompile(`^(Dir|Rule) [0-9]+\.[0-9]+$`)
	enum := map[string]map[string]bool{
		"category":     {"mandatory": true, "required": true, "advisory": true, "disapplied": true},
		"decidability": {"decidable": true, "undecidable": true},
		"scope":        {"single-tu": true, "system": true},
	}
	for _, g := range tb.Guidelines {
		if !idRe.MatchString(g.ID) || (g.Kind == "directive") != strings.HasPrefix(g.ID, "Dir ") {
			t.Errorf("%s: bad id/kind %q", g.ID, g.Kind)
		}
		if g.Kind != "directive" && g.Kind != "rule" {
			t.Errorf("%s: kind %q", g.ID, g.Kind)
		}
		if !enum["category"][g.Category] {
			t.Errorf("%s: category %q", g.ID, g.Category)
		}
		if g.Kind == "directive" {
			if g.Decidability != "n/a" || g.Scope != "n/a" {
				t.Errorf("%s: directives take n/a decidability and scope", g.ID)
			}
		} else if !enum["decidability"][g.Decidability] || !enum["scope"][g.Scope] {
			t.Errorf("%s: decidability %q scope %q", g.ID, g.Decidability, g.Scope)
		}
		if n := len(strings.Fields(g.Summary)); n == 0 || n > 15 {
			t.Errorf("%s: summary has %d words, want 1-15", g.ID, n)
		}
		if !g.AppliesTo.C90 && !g.AppliesTo.C99 && !g.AppliesTo.C11 {
			t.Errorf("%s: applies to no standard", g.ID)
		}
	}

	// Exact key sets, read from the raw JSON so unknown keys are caught.
	var raw struct {
		Guidelines []map[string]json.RawMessage `json:"guidelines"`
		Withdrawn  []map[string]json.RawMessage `json:"withdrawn"`
	}
	if err := json.Unmarshal(misradoc.C2025Table, &raw); err != nil {
		t.Fatal(err)
	}
	keys := func(m map[string]json.RawMessage) string {
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sortStrings(ks)
		return strings.Join(ks, ",")
	}
	for _, m := range raw.Guidelines {
		if got := keys(m); got != "applies_to,category,decidability,id,kind,scope,summary" {
			t.Errorf("guideline keys %s", got)
		}
	}
	for _, m := range raw.Withdrawn {
		if got := keys(m); got != "id,kind,withdrawn" {
			t.Errorf("withdrawn keys %s", got)
		}
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// TestLicenceGuard (CP 2.5, Q4): no field over 120 characters, no "text"
// key anywhere, and no six-word window of any string matches the hashed
// deny-list of MISRA headline six-word windows (testdata/deny.sha256; the phrases
// themselves are never stored).
func TestLicenceGuard(t *testing.T) {
	var doc any
	if err := json.Unmarshal(misradoc.C2025Table, &doc); err != nil {
		t.Fatal(err)
	}
	deny := loadDeny(t)
	if len(deny) < 1000 {
		t.Fatalf("deny-list has %d hashes, want the full headline set", len(deny))
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				if strings.Contains(strings.ToLower(k), "text") {
					t.Errorf("%s: a \"text\" key is not allowed", path)
				}
				walk(path+"."+k, e)
			}
		case []any:
			for _, e := range x {
				walk(path+"[]", e)
			}
		case string:
			if len(x) > 120 {
				t.Errorf("%s: %d characters, max 120", path, len(x))
			}
			w := strings.Fields(normalize(x))
			for i := 0; i+6 <= len(w); i++ {
				if deny[hash6(w[i:i+6])] {
					t.Errorf("%s: six words match a MISRA headline; reword it", path)
				}
			}
		}
	}
	walk("$", doc)
}

var nonWord = regexp.MustCompile(`[^a-z0-9 ]+`)

// normalize lowercases, drops the fi/fl/ff ligature letters the PDF
// extraction loses, and keeps only [a-z0-9 ] so both sides compare equal.
func normalize(s string) string {
	s = strings.ToLower(s)
	for _, lig := range []string{"ffi", "ffl", "fi", "fl", "ff"} {
		s = strings.ReplaceAll(s, lig, "")
	}
	return strings.Join(strings.Fields(nonWord.ReplaceAllString(s, " ")), " ")
}

func hash6(w []string) string {
	sum := sha256.Sum256([]byte(strings.Join(w, " ")))
	return hex.EncodeToString(sum[:])[:16]
}

func loadDeny(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open("testdata/deny.sha256")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l != "" && !strings.HasPrefix(l, "#") {
			out[l] = true
		}
	}
	return out
}

// TestNormalize pins the normalization shared with the deny-list generator.
func TestNormalize(t *testing.T) {
	if got := normalize("Identifier-Defined, FILE"); got != "identier dened le" {
		t.Fatalf("normalize = %q", got)
	}
}
