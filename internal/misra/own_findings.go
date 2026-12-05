package misra

import (
	"encoding/json"
	"fmt"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// OwnFinding is one entry of docs/misra/own-findings.json (CP 2.12): a known
// finding in Tartarus's own non-slice C, with the checkpoint that retires it.
type OwnFinding struct {
	Guideline       string `json:"guideline"`
	File            string `json:"file"`
	Line            int    `json:"line"`
	ToolOrManual    string `json:"tool_or_manual"`
	OwnerCheckpoint string `json:"owner_checkpoint"`
	Note            string `json:"note"`
}

// LoadOwnFindings parses the embedded own-findings baseline.
func LoadOwnFindings() ([]OwnFinding, error) {
	var doc struct {
		Entries []OwnFinding `json:"entries"`
	}
	if err := json.Unmarshal(misradoc.OwnFindings, &doc); err != nil {
		return nil, fmt.Errorf("own findings: %w", err)
	}
	return doc.Entries, nil
}
