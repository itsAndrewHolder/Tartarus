// Package compliance builds the CP 3.11 compliance report (D2: non-portability
// is loud) from the manifest, the line 1 stamps and the tier x gate matrix.
package compliance

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/stamp"
)

// GateClassifier reports whether the tier x gate matrix skips gate for tier,
// and why.
type GateClassifier func(gate, tier string) (skip bool, reason string)

// Options carries what only the caller knows. The CLI passes the gate
// catalogue and the matrix (so this package needs no import of gates);
// export passes none, since skipped gates do not belong in exported files.
type Options struct {
	Gates    []string
	Classify GateClassifier
	GNU      *GNUInventory
}

// GNUInventory is what L1-gnu-inventory (CP 4.5) counted; nil means the
// inventory has not run, which never earns a claim.
type GNUInventory struct {
	Kinds []string // extension kinds used; empty means zero uses
}

// C23Expected names the constructs that are expected, not suspicious, in a
// c23_strict slice (scanner classes MODERN_C and GNU_EXT included).
const C23Expected = "nullptr, constexpr, typeof/typeof_unqual, bool/true/false as keywords, [[attributes]], binary literals and digit separators, #embed (t_cscan classes MODERN_C and GNU_EXT are not portability warnings for this tier)"

// Claim returns the claim state shown in the banner for tiers that carry one
// (U7/U9): C++ never claims MISRA C:2025; GNU C claims it only while the
// extension inventory counts zero uses. Other tiers show their reason instead.
func Claim(tier string, inv *GNUInventory) string {
	switch {
	case tier == contract.ComplianceC23Strict:
		return "none (C23 is outside MISRA C:2025 scope)"
	case strings.HasPrefix(tier, "cxx"), strings.HasPrefix(tier, "gnu++"):
		return "none (MISRA C:2025 does not cover C++)"
	case strings.HasPrefix(tier, "gnu"):
		if inv == nil {
			return "none (GNU extension inventory not run: L1-gnu-inventory arrives in CP 4.5)"
		}
		if len(inv.Kinds) == 0 {
			return "MISRA C:2025"
		}
		return "none (uses GNU extensions: " + strings.Join(inv.Kinds, ", ") + ")"
	}
	return ""
}

// Compute builds the report for the slice in dir. Every .c/.h source (the
// header and sources; tests, harnesses and assembly excluded) counts:
// a schema=1 stamp (v1 slices are portable by definition) or a schema=2
// compliance=portable stamp is portable; a non-portable stamp is listed with
// its profile and reason; a missing or unreadable stamp is listed as
// "unstamped". The ratio comes from stamps alone, never from a code scan.
func Compute(dir string, m *contract.Manifest, opt Options) *diag.ComplianceReport {
	isQuarantine := m.Triage == "foreign_quarantine"
	tier := m.EffectiveCompliance()
	claim := Claim(tier, opt.GNU)
	reason := m.ComplianceReason
	if isQuarantine {
		tier = "quarantine"
		claim = "none (foreign_quarantine)"
		if strings.TrimSpace(reason) == "" {
			reason = m.UnverifiedBoundary
		}
	}
	cr := &diag.ComplianceReport{
		Slice:            m.Name,
		Tier:             tier,
		Portable:         !isQuarantine && tier == contract.CompliancePortable,
		Reason:           reason,
		Claim:            claim,
		NonPortableFiles: []diag.NonPortableFile{},
		SkippedGates:     []diag.ComplianceSkipGate{},
	}
	if !isQuarantine && tier == contract.ComplianceC23Strict {
		cr.ExpectedConstructs = C23Expected
	}
	files := append(append([]string{m.Header}, m.AllSources()...), m.GeneratedHeaders()...)
	seen := map[string]bool{}
	total, portable := 0, 0
	for _, f := range files {
		f = filepath.ToSlash(filepath.Clean(f))
		if f == "." || seen[f] || contract.IsAsmSource(f) {
			continue
		}
		switch strings.ToLower(filepath.Ext(f)) {
		case ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx":
		default:
			continue
		}
		seen[f] = true
		total++
		if isQuarantine {
			cr.NonPortableFiles = append(cr.NonPortableFiles, diag.NonPortableFile{File: f, Profile: "quarantine", Reason: reason})
			continue
		}
		st, ok := readStamp(filepath.Join(dir, filepath.FromSlash(f)))
		switch {
		case ok && (st.Schema == 1 || !st.NonPortable):
			portable++
		case ok:
			cr.NonPortableFiles = append(cr.NonPortableFiles, diag.NonPortableFile{File: f, Profile: st.Profile, Reason: st.Reason})
		default:
			cr.NonPortableFiles = append(cr.NonPortableFiles, diag.NonPortableFile{File: f, Profile: "unstamped"})
		}
	}
	cr.PortableRatio = Ratio(portable, total)
	if opt.Classify != nil && !isQuarantine {
		names := append([]string(nil), opt.Gates...)
		sort.Strings(names)
		for _, g := range names {
			if skip, why := opt.Classify(g, tier); skip {
				cr.SkippedGates = append(cr.SkippedGates, diag.ComplianceSkipGate{Gate: g, Reason: why})
			}
		}
	}
	return cr
}

// Ratio is portable over total; a slice with no countable sources has
// nothing non-portable and scores 1.
func Ratio(portable, total int) float64 {
	if total == 0 {
		return 1
	}
	return float64(portable) / float64(total)
}

func readStamp(path string) (stamp.Stamp, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return stamp.Stamp{}, false
	}
	first, _, _ := strings.Cut(string(b), "\n")
	return stamp.ParseLine(first)
}
