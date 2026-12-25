package diag

import (
	"fmt"
	"strings"
)

// What the proofs say of an exported function (CP 9.13l).
const (
	// ProvedEveryInput: L5-cbmc called it with any argument, in any state of the
	// slice, and nothing failed in the prover's model (64-bit addresses, 32-bit
	// int, the analysis lane). Its duties (CallerDuty) are the condition.
	ProvedEveryInput = "every_input"
	// ProvedTestValues: a proof went through it, but only with what a harness or
	// a test gives it, or only from the state that the program starts with.
	ProvedTestValues = "test_values"
	// ProvedNothing: no proof that passed went through it.
	ProvedNothing = "nothing"
)

// FunctionProofs says of how many exported functions the proofs cover every
// input, some inputs, or nothing. The three numbers add up to Exported.
type FunctionProofs struct {
	Exported   int `json:"exported"`
	EveryInput int `json:"every_input"`
	TestValues int `json:"test_values"`
	NotAtAll   int `json:"not_at_all"`
	// Gaps names each function that is not proved for every input, and why.
	Gaps []FunctionGap `json:"gaps,omitempty"`
	// Duties are what the proofs for every input take for granted. Nothing here
	// says that a caller keeps them.
	Duties []CallerDuty `json:"duties,omitempty"`
}

// FunctionGap is one function without a proof for every input.
type FunctionGap struct {
	Function string `json:"function"`
	Proved   string `json:"proved"`
	Why      string `json:"why"`
	// CoveredBy is what checks it instead, from the manifest's proof_gaps (CP 9.13m).
	CoveredBy string `json:"covered_by,omitempty"`
}

// CallerDuty is an assertion at the start of a function that speaks only of its
// parameters.
type CallerDuty struct {
	Function  string `json:"function"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Condition string `json:"condition"`
}

// Add enters one exported function. An unknown state counts as nothing.
func (p *FunctionProofs) Add(function, proved, why string) {
	switch proved {
	case ProvedEveryInput:
		p.EveryInput++
		return
	case ProvedTestValues:
		p.TestValues++
	default:
		proved = ProvedNothing
		p.NotAtAll++
	}
	p.Gaps = append(p.Gaps, FunctionGap{Function: function, Proved: proved, Why: why})
}

func (p *FunctionProofs) writeHuman(b *strings.Builder) {
	if p == nil {
		return
	}
	fmt.Fprintf(b, "      functions: %d exported: %d proved for every input (64-bit model), %d for the tests' values only, %d not at all\n",
		p.Exported, p.EveryInput, p.TestValues, p.NotAtAll)
	for _, g := range p.Gaps {
		if g.CoveredBy != "" {
			fmt.Fprintf(b, "      no proof: %s: %s; covered by %s\n", g.Function, g.Why, g.CoveredBy)
		}
	}
	for _, d := range p.Duties {
		fmt.Fprintf(b, "      duty of the caller: %s: %s (%s:%d)\n", d.Function, d.Condition, d.File, d.Line)
	}
}
