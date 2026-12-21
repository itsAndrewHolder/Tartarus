package audit

import (
	"fmt"
	"io"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// UBReport is `tartarus audit --ub` (CP 2.15): the C90 undefined-behaviour
// ledger split into items a gate catches and the residual with none.
type UBReport struct {
	Schema   int            `json:"schema"`
	Source   string         `json:"source"`
	Total    int            `json:"total"`
	Counts   map[string]int `json:"counts"`
	Covered  []misra.UBItem `json:"covered"`
	Residual []misra.UBItem `json:"residual"`
	// Limitations (CP 9.6) are the stated gaps every audit report prints.
	Limitations []string `json:"limitations"`
}

// BuildUB splits the ledger.
func BuildUB(l *misra.UBLedger) UBReport {
	cov, res := l.Split()
	return UBReport{
		Schema: 1, Source: "docs/misra/ub-ledger.json", Total: len(l.Items),
		Counts:  map[string]int{"covered": len(cov), "residual": len(res)},
		Covered: cov, Residual: res,
		Limitations: Limitations(),
	}
}

// UBSummary is the one-line pointer the GCS prints.
func UBSummary(l *misra.UBLedger) string {
	cov, res := l.Split()
	return fmt.Sprintf("tartarus audit --ub: %d C90 undefined behaviours, covered %d, residual %d", len(l.Items), len(cov), len(res))
}

// WriteText prints counts and the residual list for people.
func (r UBReport) WriteText(w io.Writer) {
	fmt.Fprintf(w, "C90 undefined-behaviour ledger (%s)\n", r.Source)
	fmt.Fprintf(w, "  total     %3d\n  covered   %3d\n  residual  %3d\n", r.Total, r.Counts["covered"], r.Counts["residual"])
	WriteLimitations(w, r.Limitations)
	if len(r.Residual) == 0 {
		return
	}
	fmt.Fprintf(w, "\nResidual (no gate catches these yet):\n")
	for _, it := range r.Residual {
		fmt.Fprintf(w, "  UB %-3d %-60s %s\n", it.Number, it.Description, strings.Join(it.Guidelines, ", "))
	}
}
