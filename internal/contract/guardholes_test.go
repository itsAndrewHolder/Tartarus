package contract

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The failing examples of CP 9.13h for this package; each names its row in
// docs/v0.4.0/research/guard-holes-2026-12-22.md.

// Row 5: a tool that failed is not debt, neither a new one nor a stored one.
func TestRatchetRefusesToolFailure(t *testing.T) {
	for _, class := range []string{diag.FaultTimeout, diag.FaultInfrastructure} {
		rep := diag.Report{Status: diag.StatusFail,
			Gates: []diag.GateResult{{Name: "L1-clang-tidy", Status: diag.StatusFail}},
			Diagnostics: []diag.Diagnostic{{Gate: "L1-clang-tidy", Tool: "clang-tidy", RuleID: "T-CLANG-TIDY",
				Severity: "error", Message: "clang-tidy did not finish", FaultClass: class}}}
		if _, _, err := BuildRatchetBaseline("demo", rep); err == nil {
			t.Errorf("%s: a tool failure was stored as debt", class)
		}
		stored := &RatchetFile{TotalDebt: 1, Buckets: map[string]int{"L1-clang-tidy|T-CLANG-TIDY|": 1}}
		if EvaluateRatchet(stored, rep).Passed {
			t.Errorf("%s: a stored bucket hides a tool failure", class)
		}
	}
}

// Row 12.
func TestLoadReviewRefusesEmptyEvidence(t *testing.T) {
	for evidence, ok := range map[string]bool{`""`: false, `"  \t"`: false, `null`: false, `"read on paper"`: true} {
		dir := t.TempDir()
		body := `{"schema":1,"directives":{"4.1":{"reviewer":"r","date":"2026-01-01","evidence":` + evidence + `,"covers":{}}}}`
		if err := os.WriteFile(filepath.Join(dir, ReviewFile), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadReview(dir); (err == nil) != ok {
			t.Errorf("evidence %s: %v", evidence, err)
		}
	}
}
