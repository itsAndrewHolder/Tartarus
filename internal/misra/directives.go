package misra

import (
	"encoding/json"
	"fmt"
	"strings"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// DirectiveRow is one C90 directive in docs/misra/directives.json (CP 2.18):
// the checkpoints that must supply its evidence, how that evidence is
// gathered, the artifact (a path or a rule id) that supplies it, and
// Tartarus's own one-line description of the gap.
type DirectiveRow struct {
	ID               string   `json:"id"`
	OwnerCheckpoints []string `json:"owner_checkpoints"`
	// EvidenceKind is one of the five evidence kinds above: a directive is
	// decided by a compiler, a static check, a dynamic run, a proof, or a
	// recorded review.
	EvidenceKind string `json:"evidence_kind"`
	Artifact     string `json:"artifact"`
	Status       string `json:"status"`
	Note         string `json:"note"`
}

// Directives is docs/misra/directives.json.
type Directives struct {
	Schema     int            `json:"schema"`
	Note       string         `json:"note"`
	Directives []DirectiveRow `json:"directives"`

	byID map[string]int
}

// evidenceKinds are the evidence kinds a directive row may name.
var evidenceKinds = []string{EvidenceCompiler, EvidenceStatic, EvidenceDynamic, EvidenceFormal, EvidenceReview}

// directiveStatuses are the statuses a directive row may take. There is no
// deviated or waived status.
var directiveStatuses = []string{StatusEnforced, StatusPartial, StatusUnenforced}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ParseDirectives decodes a directive table, refusing unknown fields (so no
// field can supply standard text), a schema other than 1, an evidence kind or
// status outside the enums, and a row without an owner.
func ParseDirectives(data []byte) (*Directives, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var d Directives
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("misra directives: %w", err)
	}
	if d.Schema != 1 {
		return nil, fmt.Errorf("misra directives: schema %d, want 1", d.Schema)
	}
	d.byID = make(map[string]int, len(d.Directives))
	for i, r := range d.Directives {
		if r.ID == "" {
			return nil, fmt.Errorf("misra directives: row %d has no id", i)
		}
		if _, dup := d.byID[r.ID]; dup {
			return nil, fmt.Errorf("misra directives: duplicate id %q", r.ID)
		}
		if !contains(evidenceKinds, r.EvidenceKind) {
			return nil, fmt.Errorf("misra directives: %s evidence kind %q is not one of %s",
				r.ID, r.EvidenceKind, strings.Join(evidenceKinds, ", "))
		}
		if !contains(directiveStatuses, r.Status) {
			return nil, fmt.Errorf("misra directives: %s status %q is not one of %s",
				r.ID, r.Status, strings.Join(directiveStatuses, ", "))
		}
		if len(r.OwnerCheckpoints) == 0 {
			return nil, fmt.Errorf("misra directives: %s has no owner checkpoint", r.ID)
		}
		for _, owner := range r.OwnerCheckpoints {
			if strings.TrimSpace(owner) == "" {
				return nil, fmt.Errorf("misra directives: %s has an empty owner checkpoint", r.ID)
			}
		}
		d.byID[r.ID] = i
	}
	return &d, nil
}

// LoadDirectives parses the embedded directive table.
func LoadDirectives() (*Directives, error) { return ParseDirectives(misradoc.Directives) }

// Row returns the row for a directive id ("Dir 4.9").
func (d *Directives) Row(id string) (DirectiveRow, bool) {
	i, ok := d.byID[id]
	if !ok {
		return DirectiveRow{}, false
	}
	return d.Directives[i], true
}
