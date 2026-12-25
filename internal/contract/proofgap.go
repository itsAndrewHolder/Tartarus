package contract

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// What a prover cannot see, and so what a proof gap may be for. A proof that is
// slow or hard is none of them.
const (
	UnseenAssembly = "assembly"
	UnseenOS       = "os"
	UnseenThreads  = "threads"
)

// ProofGap names an exported function that no proof can reach, and what checks it
// instead (CP 9.13m). L5-cbmc refuses an entry that is not true.
type ProofGap struct {
	Function string `json:"function"`
	// Unseen is one of the Unseen constants.
	Unseen string `json:"unseen"`
	// CoveredBy is a file of tests, a gate that runs them, or "review: " and a file of the slice.
	CoveredBy string `json:"covered_by"`
	Why       string `json:"why"`
}

// ReviewPrefix starts a covered_by that is neither a test nor a gate.
const ReviewPrefix = "review: "

var gapGateRe = regexp.MustCompile(`^L[2-4]-[A-Za-z0-9-]+$`)

// noBoundaryRe matches a boundary that says there is none.
var noBoundaryRe = regexp.MustCompile(`(?i)^\W*(?:(?:none|nothing|no (?:known )?(?:gaps?|boundary|boundaries|limits?))(?: (?:known|at all|that we know of|left))*|n/?a)?\W*$`)

const minGapWords = 10 // characters, as for compliance_reason

// validateProofGaps checks what can be seen without the C sources.
func (m *Manifest) validateProofGaps() error {
	if len(m.ProofGaps) == 0 {
		return nil
	}
	if m.Mode == ModeAdopted || m.Triage == "foreign_quarantine" {
		return fmt.Errorf("proof_gaps: adopted and quarantined code has no proofs, so it has no gaps in them; remove the key")
	}
	seen := map[string]bool{}
	for i, g := range m.ProofGaps {
		switch {
		case !isCIdentifier(g.Function):
			return fmt.Errorf("proof_gaps[%d]: function %q is not a C identifier", i, g.Function)
		case seen[g.Function]:
			return fmt.Errorf("proof_gaps: %s is listed twice", g.Function)
		case !slices.Contains([]string{UnseenAssembly, UnseenOS, UnseenThreads}, g.Unseen):
			return fmt.Errorf("proof_gaps: %s: unseen %q is not assembly, os or threads; a function whose proof is slow or hard needs a smaller proof, not an entry", g.Function, g.Unseen)
		case g.Unseen == UnseenThreads && m.Concurrency != "concurrent":
			return fmt.Errorf("proof_gaps: %s: unseen \"threads\" needs concurrency \"concurrent\"", g.Function)
		case len(strings.TrimSpace(g.Why)) < minGapWords:
			return fmt.Errorf("proof_gaps: %s: why must say in at least %d characters why no proof can reach it", g.Function, minGapWords)
		}
		seen[g.Function] = true
		review, isReview := strings.CutPrefix(g.CoveredBy, ReviewPrefix)
		switch {
		case isReview && len(strings.TrimSpace(review)) < minGapWords:
			return fmt.Errorf("proof_gaps: %s: covered_by must say where the review is written", g.Function)
		case !isReview && !gapGateRe.MatchString(g.CoveredBy) &&
			!slices.ContainsFunc(m.Tests, func(t string) bool { return cleanRel(t) == cleanRel(g.CoveredBy) }):
			return fmt.Errorf("proof_gaps: %s: covered_by %q is not one of the slice's tests, a gate of the layers 2 to 4 that runs them, or %q and where it is written", g.Function, g.CoveredBy, ReviewPrefix)
		}
	}
	if noBoundaryRe.MatchString(m.UnverifiedBoundary) {
		return fmt.Errorf("unverified_boundary says %q, but proof_gaps names %s: say what is not proved", m.UnverifiedBoundary, m.ProofGaps[0].Function)
	}
	return nil
}
