package audit

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
)

// limitationsJSON lists what Tartarus does not verify (CP 9.6, Q26). The
// limitation is part of the product: every audit report states it, so no
// result reads as a claim it does not make.
//
//go:embed limitations.json
var limitationsJSON []byte

// Limitation is one stated gap. Text is the line every report prints.
type Limitation struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Detail string `json:"detail"`
	Owner  string `json:"owner_checkpoint"`
}

type limitationFile struct {
	Schema      int          `json:"schema"`
	Limitations []Limitation `json:"limitations"`
}

// LoadLimitations decodes the embedded list, refusing an empty one or an
// entry without id or text.
func LoadLimitations() ([]Limitation, error) {
	var f limitationFile
	if err := json.Unmarshal(limitationsJSON, &f); err != nil {
		return nil, fmt.Errorf("limitations.json: %w", err)
	}
	if f.Schema != 1 || len(f.Limitations) == 0 {
		return nil, fmt.Errorf("limitations.json: schema %d with %d entries", f.Schema, len(f.Limitations))
	}
	for i, l := range f.Limitations {
		if l.ID == "" || l.Text == "" {
			return nil, fmt.Errorf("limitations.json: entry %d has no id or text", i)
		}
	}
	return f.Limitations, nil
}

// Limitations returns the printed line of every limitation, in file order.
// The list is embedded and checked by TestLimitations, so a decode failure
// is a build defect.
func Limitations() []string {
	list, err := LoadLimitations()
	if err != nil {
		panic(err)
	}
	out := make([]string, 0, len(list))
	for _, l := range list {
		out = append(out, l.Text)
	}
	return out
}

// WriteLimitations prints one "Limitation:" line per entry.
func WriteLimitations(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintf(w, "Limitation: %s\n", l)
	}
}
