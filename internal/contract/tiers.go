package contract

import (
	"fmt"
	"strings"
)

// Portability ladder (D2 lock 4, U9/U10): six rungs, lower is more portable.
// A slice may depend only on slices of equal or lower rank, transitively, so
// a C slice never depends on a C++ slice without any special case. The C++
// names are on the ladder already; CP 4.6a makes them valid compliance
// values. audit --tiers (8.42) and TierRatchet (4.12) read this same table.
const (
	RankPortable = 0
	RankC89LP64  = 1
	RankStrictC  = 2
	RankGNUC     = 3
	RankStrictCX = 4
	RankGNUCX    = 5
)

var tierRanks = map[string]int{
	CompliancePortable:     RankPortable,
	ComplianceC89LP64:      RankC89LP64,
	ComplianceC99Strict:    RankStrictC,
	ComplianceC11Strict:    RankStrictC,
	ComplianceC17Strict:    RankStrictC,
	ComplianceC23Strict:    RankStrictC, // C23 is a Tier 2 peer, never more portable
	ComplianceGNU99Linux:   RankGNUC,
	ComplianceGNU11Linux:   RankGNUC,
	ComplianceGNU17Linux:   RankGNUC,
	ComplianceGNU11Kernel:  RankGNUC,
	ComplianceCxx17Strict:  RankStrictCX,
	ComplianceCxx20Strict:  RankStrictCX,
	ComplianceCxx23Strict:  RankStrictCX,
	ComplianceGnuxx17Linux: RankGNUCX,
	ComplianceGnuxx20Linux: RankGNUCX,
	ComplianceGnuxx23Linux: RankGNUCX,
}

// TierRank returns a compliance tier's rung on the portability ladder.
func TierRank(compliance string) (int, bool) {
	r, ok := tierRanks[compliance]
	return r, ok
}

// ContagionEdge is one dependency edge that breaks the firewall. FromDir is
// the dependent's directory (its tartarus.json holds the edge).
type ContagionEdge struct {
	From, FromTier, FromTriage, FromMode string
	To, ToTier, ToTriage, ToMode         string
	FromDir                              string
	Why                                  string
	Quarantine                           bool // the Q10 quarantine rule is among the reasons
	Adopted                              bool // the Q10 adopted-mode rule is among the reasons
	// Memory: the CP 7.1 storage rule is the edge's only reason (a no_alloc
	// slice depends on a static or paged one, which would hide containers).
	Memory     bool
	FromMemory string
	ToMemory   string
}

// RuleID is T-L0-MEMORY-POLICY for an edge broken only by the storage rule
// (CP 7.1), else T-L0-TIER-CONTAGION.
func (ed ContagionEdge) RuleID() string {
	if ed.Memory {
		return "T-L0-MEMORY-POLICY"
	}
	return "T-L0-TIER-CONTAGION"
}

// TierContagionError lists every offending edge (T-L0-TIER-CONTAGION).
type TierContagionError struct {
	Edges []ContagionEdge
}

func (e *TierContagionError) Error() string {
	parts := make([]string, len(e.Edges))
	for i, ed := range e.Edges {
		parts[i] = ed.Message()
	}
	return strings.Join(parts, "; ")
}

// Message renders one edge for a diagnostic.
func (ed ContagionEdge) Message() string {
	from, to := ed.FromTier, ed.ToTier
	if ed.FromMode == modeAdopted && from == "" {
		from = "mode " + modeAdopted
	}
	if ed.ToMode == modeAdopted && to == "" {
		to = "mode " + modeAdopted
	}
	if ed.Quarantine {
		from += ", triage " + ed.FromTriage
		to += ", triage " + ed.ToTriage
	}
	if ed.Memory {
		from, to = "memory "+ed.FromMemory, "memory "+ed.ToMemory
	}
	return fmt.Sprintf("slice %q (%s) depends on slice %q (%s): %s", ed.From, from, ed.To, to, ed.Why)
}

// Hint is the fix for this edge: no tier change fixes a quarantine or adopted edge.
func (ed ContagionEdge) Hint() string {
	if ed.Memory {
		return "Declare the dependent's memory as " + ed.ToMemory + " (it uses containers through the dependency), or depend on a no_alloc slice instead (compliant-mechanism catalogue " + MemoryMechanism + ")."
	}
	if ed.FromMemory != "" {
		return ed.tierHint() + " The storage policies conflict too: declare the dependent's memory as " + ed.ToMemory + ", or depend on a no_alloc slice."
	}
	return ed.tierHint()
}

func (ed ContagionEdge) tierHint() string {
	if ed.Adopted {
		return "Replace the adopted dependency with a verified slice of the dependent's tier or lower, or isolate it behind a foreign_quarantine shell (adopted projects are never Tier 0)."
	}
	if ed.Quarantine {
		return "Replace the quarantine dependency with a portable interface in a slice of the dependent's tier or lower, or make the dependent itself a foreign_quarantine shell."
	}
	return "Raise the dependent's compliance tier honestly (with a compliance_reason), or move the needed code behind a portable interface in a slice of the dependent's tier or lower."
}

type depEdge struct {
	from, to *Manifest
	fromDir  string
}

const (
	triageQuarantine = "foreign_quarantine"
	modeAdopted      = ModeAdopted
)

// checkTierContagion checks every edge of the resolved graph (the root's and
// every dependency's own), so a breach anywhere below the root is found; with
// every edge monotone, every transitive pair is too. There is no override.
func checkTierContagion(edges []depEdge) []ContagionEdge {
	var out []ContagionEdge
	for _, e := range edges {
		ft, tt := e.from.EffectiveCompliance(), e.to.EffectiveCompliance()
		edge := ContagionEdge{
			From: e.from.Name, FromTier: ft, FromTriage: e.from.Triage, FromMode: e.from.Mode,
			To: e.to.Name, ToTier: tt, ToTriage: e.to.Triage, ToMode: e.to.Mode,
			FromDir: e.fromDir,
		}
		var whys []string
		// Q10 (CP 4.9): adopted projects carry no compliance tier and are never
		// Tier 0; only another adopted project or a foreign_quarantine shell
		// may depend on adopted code. Conversely, an adopted project may depend
		// on any verified tier or quarantine shell without contaminating it.
		if e.to.Mode == modeAdopted {
			if e.from.Mode != modeAdopted && e.from.Triage != triageQuarantine {
				edge.Adopted = true
				whys = append(whys, "only an adopted-mode project or foreign_quarantine shell may depend on adopted code")
			}
		} else if e.from.Mode != modeAdopted {
			fr, fok := TierRank(ft)
			tr, tok := TierRank(tt)
			switch {
			case !fok || !tok:
				// Defence in depth: LoadManifest rejects unknown tiers, so this
				// fires only if ComplianceNames and the ladder drift apart.
				whys = append(whys, "a tier is not on the portability ladder")
			case tr > fr:
				whys = append(whys, fmt.Sprintf("a dependency may not be less portable than its dependent (rank %d > %d)", tr, fr))
			}
		}
		// Q10: only quarantine shells and adopted-mode projects may depend on
		// quarantine code.
		if e.to.Triage == triageQuarantine && e.from.Triage != triageQuarantine && e.from.Mode != modeAdopted {
			edge.Quarantine = true
			whys = append(whys, "only a foreign_quarantine shell or adopted-mode project may depend on quarantine code")
		}
		// CP 7.1: a no_alloc slice promises no containers, so it may not
		// depend on a static or paged slice that would hide them. Adopted
		// projects make no storage claim.
		if e.from.Mode != modeAdopted && e.to.Mode != modeAdopted &&
			e.from.Memory == MemoryNoAlloc && IsContainerMemory(e.to.Memory) {
			edge.FromMemory, edge.ToMemory = e.from.Memory, e.to.Memory
			edge.Memory = len(whys) == 0
			whys = append(whys, fmt.Sprintf("a no_alloc slice may not depend on a %s slice, which would hide containers", e.to.Memory))
		}
		if len(whys) > 0 {
			edge.Why = strings.Join(whys, "; ")
			out = append(out, edge)
		}
	}
	return out
}

// CheckDepEdge applies the firewall to one dependent -> dependency edge.
// Used for tiers no manifest can declare yet (the C++ rungs, until CP 4.6a).
func CheckDepEdge(from, to *Manifest) []ContagionEdge {
	return checkTierContagion([]depEdge{{from: from, to: to}})
}
