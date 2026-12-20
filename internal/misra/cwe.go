package misra

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// GuidelineCWE is one docs/misra/c2025-cwe.json entry (CP 8.17, D17): the CWE
// ids MISRA C:2025 Addendum 5 maps to one guideline. The file holds numbers
// only; LoadGuidelineCWE rejects any other field, so no licensed prose can be
// stored in it. scripts/misra-cwe-extract.sh re-derives it from the owner's
// copy of the Addendum, printing numbers only.
type GuidelineCWE struct {
	Guideline string   `json:"guideline"`
	CWE       []string `json:"cwe"`
}

var (
	cweOnce sync.Once
	cweRows []GuidelineCWE
	cweByID map[string][]string
	cweErr  error
)

// LoadGuidelineCWE parses the embedded Addendum 5 pairs. Unknown keys are an
// error.
func LoadGuidelineCWE() ([]GuidelineCWE, error) {
	cweOnce.Do(func() {
		dec := json.NewDecoder(bytes.NewReader(misradoc.C2025CWE))
		dec.DisallowUnknownFields()
		var rows []GuidelineCWE
		if err := dec.Decode(&rows); err != nil {
			cweErr = fmt.Errorf("docs/misra/c2025-cwe.json: %w", err)
			return
		}
		cweRows = rows
		cweByID = make(map[string][]string, len(rows))
		for _, r := range rows {
			cweByID[r.Guideline] = r.CWE
		}
	})
	return cweRows, cweErr
}

// CWEFor returns the Addendum 5 CWE ids of a guideline ("Rule 22.2",
// "Dir 4.1", or the short forms "22.2" and "Dir 4.1" used by RuleDoc
// Guidelines). Nil when MISRA maps none.
func CWEFor(guideline string) []string {
	if _, err := LoadGuidelineCWE(); err != nil {
		return nil
	}
	return cweByID[CanonicalGuidelineID(guideline)]
}

// CanonicalGuidelineID turns a RuleDoc guideline ("17.7", "Dir 4.7") into the
// facts table's id ("Rule 17.7", "Dir 4.7").
func CanonicalGuidelineID(g string) string {
	g = strings.TrimSpace(g)
	if strings.HasPrefix(g, "Rule ") || strings.HasPrefix(g, "Dir ") {
		return g
	}
	return "Rule " + g
}
