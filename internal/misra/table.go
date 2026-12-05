// Package misra loads the facts-only MISRA C:2025 table (CP 2.5, Q4). The
// table holds ids, categories, applicability, decidability, scope and
// Tartarus's own one-line summaries; it never holds MISRA text.
package misra

import (
	"encoding/json"
	"fmt"
	"sync"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// AppliesTo says which C standards a guideline applies to.
type AppliesTo struct {
	C90 bool `json:"c90"`
	C99 bool `json:"c99"`
	C11 bool `json:"c11"`
}

// Guideline is one active MISRA C:2025 directive or rule.
type Guideline struct {
	ID           string    `json:"id"`           // "Dir 4.1", "Rule 8.1"
	Kind         string    `json:"kind"`         // directive | rule
	Category     string    `json:"category"`     // mandatory | required | advisory | disapplied
	AppliesTo    AppliesTo `json:"applies_to"`   // C90 / C99 / C11
	Decidability string    `json:"decidability"` // decidable | undecidable | n/a (directives)
	Scope        string    `json:"scope"`        // single-tu | system | n/a (directives)
	Summary      string    `json:"summary"`      // Tartarus's own words, <= 15 words
}

// Withdrawn is a guideline id retired since MISRA C:2023, with its successor.
type Withdrawn struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Withdrawn struct {
		Successor string `json:"successor"`
	} `json:"withdrawn"`
}

// Table is the whole facts-only table.
type Table struct {
	Standard   string      `json:"standard"`
	Note       string      `json:"note"`
	Guidelines []Guideline `json:"guidelines"`
	Withdrawn  []Withdrawn `json:"withdrawn"`

	tier0Once sync.Once
	tier0Res  map[string]Resolved

	byID map[string]int
}

// Load parses the embedded table.
func Load() (*Table, error) {
	return Parse(misradoc.C2025Table)
}

// Parse parses a table document and indexes it by id.
func Parse(data []byte) (*Table, error) {
	var t Table
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("misra table: %w", err)
	}
	t.byID = make(map[string]int, len(t.Guidelines))
	for i, g := range t.Guidelines {
		if _, dup := t.byID[g.ID]; dup {
			return nil, fmt.Errorf("misra table: duplicate id %q", g.ID)
		}
		t.byID[g.ID] = i
	}
	return &t, nil
}

// Lookup returns the active guideline with this id ("Rule 8.1").
func (t *Table) Lookup(id string) (Guideline, bool) {
	i, ok := t.byID[id]
	if !ok {
		return Guideline{}, false
	}
	return t.Guidelines[i], true
}

// Successor returns the replacement for a withdrawn id, if it is one.
func (t *Table) Successor(id string) (string, bool) {
	for _, w := range t.Withdrawn {
		if w.ID == id {
			return w.Withdrawn.Successor, true
		}
	}
	return "", false
}
