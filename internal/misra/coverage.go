package misra

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// Coverage statuses (CP 2.7, Q5; CP 8.6 adds disapplied for GRP-replaced rules).
// "enforced" and "disapplied" need a passing fixture proving enforcement/replacement.
const (
	StatusEnforced   = "enforced"
	StatusPartial    = "partial"
	StatusUnenforced = "unenforced"
	StatusDisapplied = "disapplied"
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
	ReplacedBy       string   `json:"replaced_by,omitempty"`
	EvidenceKind     []string `json:"evidence_kind"`
	EnforcingRuleIDs []string `json:"enforcing_rule_ids"`
	Fixture          string   `json:"fixture"`
	OwnerCheckpoint  string   `json:"owner_checkpoint"`
	Note             string   `json:"note"`
}

// ValidateDisappliedRow (CP 8.6) checks that a coverage row with status
// "disapplied" names a registered replacement rule ID and an existing fixture
// directory under testdata/.
func ValidateDisappliedRow(r CoverageRow, repoRoot string, ruleExists func(string) bool) error {
	if r.Status != StatusDisapplied {
		return nil
	}
	repl := strings.TrimSpace(r.ReplacedBy)
	if repl == "" {
		return fmt.Errorf("%s: disapplied coverage row must set replaced_by", r.ID)
	}
	if ruleExists == nil || !ruleExists(repl) {
		return fmt.Errorf("%s: disapplied coverage row replaced_by %q is not a registered rule", r.ID, repl)
	}
	if !strings.HasPrefix(r.Fixture, "testdata/") {
		return fmt.Errorf("%s: disapplied coverage row must point to a testdata/ fixture (got %q)", r.ID, r.Fixture)
	}
	fixPath := filepath.Join(repoRoot, filepath.FromSlash(r.Fixture))
	st, err := os.Stat(fixPath)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("%s: disapplied coverage row fixture directory missing: %s", r.ID, fixPath)
	}
	return nil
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
	return t.SeverityForCompliance(id, "")
}

// IsTier0Compliance reports whether a compliance string names Tier 0
// (empty, "portable", or "tier0").
func IsTier0Compliance(compliance string) bool {
	c := strings.TrimSpace(strings.ToLower(compliance))
	return c == "" || c == "portable" || c == "tier0"
}

// SeverityForCompliance (CP 8.1) returns the MISRA category for a guideline
// under the given compliance tier: in Tier 0 ("", "portable", "tier0") it
// returns the Tier 0 GRP category for C90 guidelines (Required -> Mandatory,
// Advisory -> Required); in Tiers 1-3 it returns the original MISRA C:2025
// category.
func (t *Table) SeverityForCompliance(id, compliance string) (string, bool) {
	g, ok := t.Lookup(id)
	if !ok {
		return "", false
	}
	if IsTier0Compliance(compliance) {
		if r, ok := t.tier0()[g.ID]; ok {
			return r.Tier0, true
		}
	}
	return g.Category, true
}

var (
	defaultTableOnce sync.Once
	defaultTable     *Table
	defaultTableErr  error
)

// GuidelineSeverity resolves a guideline's category under compliance against
// the embedded MISRA C:2025 facts table (parsed once and cached).
func GuidelineSeverity(id, compliance string) (string, bool) {
	defaultTableOnce.Do(func() {
		defaultTable, defaultTableErr = Load()
	})
	if defaultTableErr != nil || defaultTable == nil {
		return "", false
	}
	return defaultTable.SeverityForCompliance(id, compliance)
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

// HasMandatoryOwner checks the coverage declaration. The Mandatory fixture
// tests separately verify registration and replay the named evidence.
func (r CoverageRow) HasMandatoryOwner() bool {
	if len(r.EnforcingRuleIDs) == 0 || r.Fixture == "" || len(r.EvidenceKind) == 0 {
		return false
	}
	if r.Status == StatusEnforced {
		return true
	}
	kinds := map[string]bool{}
	for _, k := range r.EvidenceKind {
		kinds[k] = true
	}
	return r.Status == StatusPartial && len(kinds) >= 2 && (kinds[EvidenceFormal] || kinds[EvidenceDynamic] || kinds[EvidenceReview])
}
