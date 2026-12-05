package misra

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// Categories, as the facts table spells them.
const (
	CatMandatory  = "mandatory"
	CatRequired   = "required"
	CatAdvisory   = "advisory"
	CatDisapplied = "disapplied"
)

// GRPRule re-categorizes every guideline whose original category matches.
type GRPRule struct {
	Match     string `json:"match"` // "category=<category>"
	To        string `json:"to"`
	Rationale string `json:"rationale"`
}

// GRPOverride re-categorizes one guideline, taking precedence over Rules.
type GRPOverride struct {
	ID         string `json:"id"`
	To         string `json:"to"`
	Scope      string `json:"scope,omitempty"`
	ReplacedBy string `json:"replaced_by,omitempty"`
	Rationale  string `json:"rationale"`
}

// GRP is a Guideline Re-categorization Plan (docs/misra/grp.json, CP 2.9).
type GRP struct {
	Schema    int           `json:"schema"`
	Standard  string        `json:"standard"`
	Tier      int           `json:"tier"`
	Edition   string        `json:"edition"`
	Note      string        `json:"note"`
	Rules     []GRPRule     `json:"rules"`
	Overrides []GRPOverride `json:"overrides"`
}

// Resolved is one guideline's original and Tier 0 category.
type Resolved struct {
	Original   string
	Tier0      string
	Scope      string // set when the Tier 0 category applies to part of the guideline
	ReplacedBy string
}

// LoadGRP parses the embedded Tier 0 plan.
func LoadGRP() (*GRP, error) { return ParseGRP(misradoc.GRP) }

// ParseGRP decodes a plan; Resolve checks it.
func ParseGRP(data []byte) (*GRP, error) {
	var p GRP
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("misra grp: %w", err)
	}
	if p.Schema != 1 || p.Tier != 0 {
		return nil, fmt.Errorf("misra grp: schema %d tier %d, want schema 1 tier 0", p.Schema, p.Tier)
	}
	return &p, nil
}

// LegalMove reports whether MISRA allows re-categorizing from -> to:
// Advisory may become Required, Mandatory or Disapplied; Required may become
// Mandatory; Mandatory and Disapplied never change.
func LegalMove(from, to string) error {
	if from == to {
		return nil
	}
	switch {
	case from == CatAdvisory && (to == CatRequired || to == CatMandatory || to == CatDisapplied):
		return nil
	case from == CatRequired && to == CatMandatory:
		return nil
	}
	return fmt.Errorf("illegal re-categorization %s -> %s", from, to)
}

// Resolve applies the plan to every guideline of the plan's edition and
// returns the result keyed by id ("Rule 8.1"). It fails on any illegal move,
// an unknown or non-edition override id, a duplicate override or a bad rule.
func (p *GRP) Resolve(t *Table) (map[string]Resolved, error) {
	if p.Edition != "c90" {
		return nil, fmt.Errorf("misra grp: edition %q, want c90", p.Edition)
	}
	byCat := map[string]string{}
	for _, r := range p.Rules {
		cat, ok := strings.CutPrefix(r.Match, "category=")
		if !ok || !knownCategory(cat) || !knownCategory(r.To) {
			return nil, fmt.Errorf("misra grp: bad rule %q -> %q", r.Match, r.To)
		}
		if _, dup := byCat[cat]; dup {
			return nil, fmt.Errorf("misra grp: two rules match %q", r.Match)
		}
		if err := LegalMove(cat, r.To); err != nil {
			return nil, fmt.Errorf("misra grp: rule %q: %w", r.Match, err)
		}
		byCat[cat] = r.To
	}
	out := map[string]Resolved{}
	for _, g := range t.Guidelines {
		if !g.AppliesTo.C90 {
			continue
		}
		to, ok := byCat[g.Category]
		if !ok {
			to = g.Category
		}
		out[g.ID] = Resolved{Original: g.Category, Tier0: to}
	}
	seen := map[string]bool{}
	for _, o := range p.Overrides {
		r, ok := out[o.ID]
		if !ok {
			return nil, fmt.Errorf("misra grp: override %q is not a C90 guideline", o.ID)
		}
		if seen[o.ID] {
			return nil, fmt.Errorf("misra grp: %s overridden twice", o.ID)
		}
		seen[o.ID] = true
		if !knownCategory(o.To) {
			return nil, fmt.Errorf("misra grp: override %s: unknown category %q", o.ID, o.To)
		}
		if err := LegalMove(r.Original, o.To); err != nil {
			return nil, fmt.Errorf("misra grp: override %s: %w", o.ID, err)
		}
		if o.To == CatDisapplied && o.Scope == "" && o.ReplacedBy == "" {
			return nil, fmt.Errorf("misra grp: override %s disapplies without a scope or a replacement", o.ID)
		}
		if o.To != CatDisapplied && (o.Scope != "" || o.ReplacedBy != "") {
			return nil, fmt.Errorf("misra grp: override %s: scope and replaced_by belong to disapplications", o.ID)
		}
		if strings.TrimSpace(o.Rationale) == "" {
			return nil, fmt.Errorf("misra grp: override %s needs a rationale", o.ID)
		}
		r.Tier0, r.Scope, r.ReplacedBy = o.To, o.Scope, o.ReplacedBy
		out[o.ID] = r
	}
	return out, nil
}

func knownCategory(c string) bool {
	return c == CatMandatory || c == CatRequired || c == CatAdvisory || c == CatDisapplied
}

var (
	tier0Once sync.Once
	tier0     map[string]Resolved
	tier0Err  error
)

// Tier0 resolves the embedded plan against the embedded facts table, once.
// Table.Severity uses it only when called on that same table.
func Tier0() (map[string]Resolved, error) {
	tier0Once.Do(func() {
		t, err := Load()
		if err != nil {
			tier0Err = err
			return
		}
		p, err := LoadGRP()
		if err != nil {
			tier0Err = err
			return
		}
		tier0, tier0Err = p.Resolve(t)
	})
	return tier0, tier0Err
}
