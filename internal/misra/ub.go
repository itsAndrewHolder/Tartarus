package misra

import (
	"encoding/json"
	"fmt"
	"strings"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// UBGates are the gate families a ledger item may name (CP 2.15).
var UBGates = []string{"compiler", "L1", "UBSan", "ASan", "MSan", "TySan", "TSan", "CBMC", "diff-exec"}

// UBItem is one C90 undefined behaviour in docs/misra/ub-ledger.json: its
// number in the MISRA C:2025 C90 undefined-behaviour appendix, Tartarus's
// own description (at most 12 words, never the standard's wording), the
// guidelines that prevent it, the gates that catch it with the concrete
// rule, fixture or proof that shows it, and whether nothing catches it.
type UBItem struct {
	Number      int    `json:"number"`
	Description string `json:"description"`
	// Precision is "item" when the description names the behaviour, or
	// "area" when it names only the family of a C90-only item.
	Precision  string   `json:"description_precision"`
	Guidelines []string `json:"guidelines"`
	Gates      []string `json:"gates"`
	Evidence   []string `json:"evidence"`
	Residual   bool     `json:"residual"`
}

// UBLedger is docs/misra/ub-ledger.json.
type UBLedger struct {
	Schema int      `json:"schema"`
	Source string   `json:"source"`
	Note   string   `json:"note"`
	Items  []UBItem `json:"items"`
}

// ParseUBLedger decodes a ledger, refusing unknown fields (no text field
// can be added by accident).
func ParseUBLedger(data []byte) (*UBLedger, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var l UBLedger
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("ub ledger: %w", err)
	}
	return &l, nil
}

// LoadUBLedger parses the embedded ledger.
func LoadUBLedger() (*UBLedger, error) { return ParseUBLedger(misradoc.UBLedger) }

// Split returns the covered and residual items, in ledger order.
func (l *UBLedger) Split() (covered, residual []UBItem) {
	covered, residual = []UBItem{}, []UBItem{}
	for _, it := range l.Items {
		if it.Residual {
			residual = append(residual, it)
		} else {
			covered = append(covered, it)
		}
	}
	return covered, residual
}
