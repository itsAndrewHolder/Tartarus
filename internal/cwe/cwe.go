// Package cwe loads Tartarus's facts-only CWE reference and its own
// evidence-backed CWE claims (CP 8.17).
//
// CWE is handled exactly like MISRA C:2025: the repository holds CWE id
// numbers, facts about them (kind, abstraction, status, MITRE's mapping-usage
// verdict) and Tartarus's own one-line wording, never MITRE's names or
// descriptions. scripts/cwe-refresh.sh checks the facts and the wording
// against the pinned release.
//
// Two layers of CWE tags exist and are always shown with their source:
//   - MISRA: MISRA C:2025 Addendum 5's guideline -> CWE pairs
//     (internal/misra, docs/misra/c2025-cwe.json).
//   - Tartarus: this package's Claims, each naming the fixtures that fail
//     with the rule and whose planted defect is an instance of the weakness.
package cwe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	cwedoc "github.com/itsAndrewHolder/Tartarus/docs/cwe"
)

// IDPattern is the only accepted spelling of a CWE id.
var IDPattern = regexp.MustCompile(`^CWE-[1-9][0-9]*$`)

// Mapping-usage verdicts MITRE attaches to each id. Tartarus's own claims may
// use Allowed, or Allowed-with-Review with a written review note; MISRA's
// published pairs are kept as published.
const (
	UsageAllowed           = "Allowed"
	UsageAllowedWithReview = "Allowed-with-Review"
	UsageDiscouraged       = "Discouraged"
	UsageProhibited        = "Prohibited"
)

// Claim layers. Language (Ambrosia) and kernel (OlympOS) are reserved for the
// layers that will later prevent a weakness by construction.
const (
	LayerLint  = "lint"
	LayerGate  = "gate"
	LayerProof = "proof"
)

// ClaimLayers is the closed set of layers a claim may name today.
var ClaimLayers = map[string]bool{LayerLint: true, LayerGate: true, LayerProof: true}

// Entry is one CWE id: facts plus Tartarus's own summary.
type Entry struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Abstraction string `json:"abstraction,omitempty"`
	Status      string `json:"status"`
	Usage       string `json:"usage"`
	Summary     string `json:"summary"`
}

// IDList is a list of ids, such as the Top 25.
type IDList struct {
	Year int      `json:"year,omitempty"`
	IDs  []string `json:"ids"`
}

// Reference is docs/cwe/cwe-ids.json.
type Reference struct {
	Schema       int     `json:"schema"`
	CWEVersion   string  `json:"cwe_version"`
	CWEDate      string  `json:"cwe_date"`
	CWEZipSHA256 string  `json:"cwe_zip_sha256"`
	Note         string  `json:"note"`
	Top25        IDList  `json:"top25"`
	MemorySafety IDList  `json:"memory_safety"`
	Entries      []Entry `json:"entries"`

	byID map[string]Entry
}

// Lookup returns one id's entry. A nil Reference has no entries.
func (r *Reference) Lookup(id string) (Entry, bool) {
	if r == nil {
		return Entry{}, false
	}
	e, ok := r.byID[id]
	return e, ok
}

// Top25Rank returns the 1-based Top 25 rank of id, or 0.
func (r *Reference) Top25Rank(id string) int {
	if r == nil {
		return 0
	}
	for i, x := range r.Top25.IDs {
		if x == id {
			return i + 1
		}
	}
	return 0
}

// MemorySafe reports whether id is in the memory-safety grouping.
func (r *Reference) MemorySafe(id string) bool {
	if r == nil {
		return false
	}
	for _, x := range r.MemorySafety.IDs {
		if x == id {
			return true
		}
	}
	return false
}

// Claim is one Tartarus claim that a rule catches a weakness.
type Claim struct {
	Rule     string   `json:"rule"`
	CWE      string   `json:"cwe"`
	Layer    string   `json:"layer"`
	Fixtures []string `json:"fixtures"`
	Reason   string   `json:"reason"`
	Review   string   `json:"review,omitempty"`
}

// Candidate is a weakness a rule should catch but no fixture proves yet. It
// is never shown as a tag.
type Candidate struct {
	Rule  string `json:"rule"`
	CWE   string `json:"cwe"`
	Layer string `json:"layer"`
	Needs string `json:"needs"`
}

// Mapping is docs/cwe/tartarus-cwe.json.
type Mapping struct {
	Schema     int         `json:"schema"`
	Note       string      `json:"note"`
	Claims     []Claim     `json:"claims"`
	Candidates []Candidate `json:"candidates"`

	byRule map[string][]Claim
}

// ClaimsForRule returns the claims on rule, sorted by CWE number. It reads an
// index built once at load time (rule lookups run once per SARIF result).
func (m *Mapping) ClaimsForRule(rule string) []Claim {
	if m == nil {
		return nil
	}
	if m.byRule == nil { // a Mapping not built by LoadMapping: scan, never mutate
		var out []Claim
		for _, c := range m.Claims {
			if c.Rule == rule {
				out = append(out, c)
			}
		}
		sort.Slice(out, func(i, j int) bool { return Less(out[i].CWE, out[j].CWE) })
		return out
	}
	return append([]Claim(nil), m.byRule[rule]...)
}

func (m *Mapping) index() {
	m.byRule = map[string][]Claim{}
	for _, c := range m.Claims {
		m.byRule[c.Rule] = append(m.byRule[c.Rule], c)
	}
	for _, cs := range m.byRule {
		sort.Slice(cs, func(i, j int) bool { return Less(cs[i].CWE, cs[j].CWE) })
	}
}

// ClaimsForCWE returns the claims on id, sorted by rule.
func (m *Mapping) ClaimsForCWE(id string) []Claim {
	if m == nil {
		return nil
	}
	var out []Claim
	for _, c := range m.Claims {
		if c.CWE == id {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out
}

// CandidatesForCWE returns the candidates on id, sorted by rule.
func (m *Mapping) CandidatesForCWE(id string) []Candidate {
	if m == nil {
		return nil
	}
	var out []Candidate
	for _, c := range m.Candidates {
		if c.CWE == id {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out
}

// Number returns the numeric part of a CWE id (0 when malformed).
func Number(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "CWE-"))
	if err != nil {
		return 0
	}
	return n
}

// Less orders CWE ids numerically.
func Less(a, b string) bool { return Number(a) < Number(b) }

// SortIDs sorts ids numerically and drops duplicates.
func SortIDs(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return Less(out[i], out[j]) })
	return out
}

// SARIFTag is the conventional SARIF/GitHub tag for a CWE id
// ("external/cwe/cwe-416"); "" for a malformed id, which callers skip.
func SARIFTag(id string) string {
	if !IDPattern.MatchString(id) {
		return ""
	}
	return "external/cwe/cwe-" + strconv.Itoa(Number(id))
}

func strictDecode(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

var (
	refOnce sync.Once
	ref     *Reference
	refErr  error
	mapOnce sync.Once
	mapping *Mapping
	mapErr  error
)

// LoadReference parses the embedded docs/cwe/cwe-ids.json. Unknown fields are
// an error, so no prose field can be added unnoticed.
func LoadReference() (*Reference, error) {
	refOnce.Do(func() {
		var r Reference
		if err := strictDecode(cwedoc.IDs, &r); err != nil {
			refErr = fmt.Errorf("docs/cwe/cwe-ids.json: %w", err)
			return
		}
		r.byID = make(map[string]Entry, len(r.Entries))
		for _, e := range r.Entries {
			r.byID[e.ID] = e
		}
		ref = &r
	})
	return ref, refErr
}

// LoadMapping parses the embedded docs/cwe/tartarus-cwe.json, strictly.
func LoadMapping() (*Mapping, error) {
	mapOnce.Do(func() {
		var m Mapping
		if err := strictDecode(cwedoc.Tartarus, &m); err != nil {
			mapErr = fmt.Errorf("docs/cwe/tartarus-cwe.json: %w", err)
			return
		}
		m.index()
		mapping = &m
	})
	return mapping, mapErr
}
