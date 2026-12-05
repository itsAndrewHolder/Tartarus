package misra

import (
	"encoding/json"
	"fmt"
	"strings"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// Coverage statuses (CP 2.7, Q5). "enforced" needs a passing negative
// fixture that triggers it; honesty about the rest is the point.
const (
	StatusEnforced   = "enforced"
	StatusPartial    = "partial"
	StatusUnenforced = "unenforced"
	StatusNAEdition  = "n/a(edition)"
)

// Evidence kinds: how a guideline is checked.
const (
	EvidenceCompiler = "compiler"
	EvidenceStatic   = "static-decidable"
	EvidenceDynamic  = "dynamic"
	EvidenceFormal   = "formal"
	EvidenceReview   = "review"
)

// CoverageRow is one C90 guideline's enforcement status in Tartarus.
type CoverageRow struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	EvidenceKind     []string `json:"evidence_kind"`
	EnforcingRuleIDs []string `json:"enforcing_rule_ids"`
	Fixture          string   `json:"fixture"`
	OwnerCheckpoint  string   `json:"owner_checkpoint"`
	Note             string   `json:"note"`
}

// Coverage is docs/misra/coverage.json.
type Coverage struct {
	Schema   int           `json:"schema"`
	Standard string        `json:"standard"`
	Note     string        `json:"note"`
	Rows     []CoverageRow `json:"rows"`

	byID map[string]int
}

// LoadCoverage parses the embedded coverage table.
func LoadCoverage() (*Coverage, error) {
	var c Coverage
	if err := json.Unmarshal(misradoc.Coverage, &c); err != nil {
		return nil, fmt.Errorf("misra coverage: %w", err)
	}
	c.byID = make(map[string]int, len(c.Rows))
	for i, r := range c.Rows {
		if _, dup := c.byID[r.ID]; dup {
			return nil, fmt.Errorf("misra coverage: duplicate id %q", r.ID)
		}
		c.byID[r.ID] = i
	}
	return &c, nil
}

// Row returns the coverage row for a guideline id ("Rule 17.2").
func (c *Coverage) Row(id string) (CoverageRow, bool) {
	i, ok := c.byID[id]
	if !ok {
		return CoverageRow{}, false
	}
	return c.Rows[i], true
}

// Evidence joins the evidence kinds for display.
func (r CoverageRow) Evidence() string {
	return strings.Join(r.EvidenceKind, ", ")
}

// Severity is the category Tartarus reports a guideline at: its Tier 0
// category from the re-categorization plan for C90 guidelines (CP 2.9), and
// its MISRA category for the rest.
func (t *Table) Severity(id string) (string, bool) {
	g, ok := t.Lookup(id)
	if !ok {
		return "", false
	}
	if r, ok := t.tier0()[id]; ok {
		return r.Tier0, true
	}
	return g.Category, true
}

// tier0 resolves the embedded plan against this table once; a table the
// plan does not resolve against reports MISRA categories.
func (t *Table) tier0() map[string]Resolved {
	t.tier0Once.Do(func() {
		if p, err := LoadGRP(); err == nil {
			t.tier0Res, _ = p.Resolve(t)
		}
	})
	return t.tier0Res
}
