// Package audit builds compliance reports over a slice (CP 2.13).
package audit

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// GCS statuses (Q39, E8). There is no deviated or waived status: a guideline
// is compliant, Disapplied by the GRP, or not yet (with an owner).
const (
	StatusCompliant       = "compliant"
	StatusDisapplied      = "disapplied-by-GRP"
	StatusFinding         = "finding"
	StatusUnenforced      = "unenforced"
	StatusEvidenceMissing = "evidence-missing"
)

// Statuses lists every GCS status in report order.
var Statuses = []string{StatusCompliant, StatusDisapplied, StatusFinding, StatusUnenforced, StatusEvidenceMissing}

// reviewOwner is the checkpoint that supplies the per-slice review evidence
// a review directive needs (CP 2.17): a directive with no fresh attestation is
// evidence-missing against it.
const reviewOwner = "2.17"

// reviewStaleRuleID marks GCS evidence for a directive whose recorded review
// attestation no longer matches the slice content (CP 2.17).
const reviewStaleRuleID = "T-REVIEW-STALE"

// Row is one C90 guideline in the Guideline Compliance Summary. It carries
// identifiers and categories only, never MISRA text.
type Row struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	OriginalCategory string   `json:"original_category"`
	Tier0Category    string   `json:"tier0_category"`
	Status           string   `json:"status"`
	ReplacedBy       string   `json:"replaced_by,omitempty"`
	EvidenceKind     []string `json:"evidence_kind"`
	Evidence         []string `json:"evidence"`
	OwnerCheckpoint  string   `json:"owner_checkpoint"`
	CoverageStatus   string   `json:"coverage_status,omitempty"`
}

// GCS is the Guideline Compliance Summary of one slice.
type GCS struct {
	Schema                 int            `json:"schema"`
	Standard               string         `json:"standard"`
	Claim                  string         `json:"claim,omitempty"`
	Slice                  string         `json:"slice"`
	Report                 string         `json:"report"`
	Deviation              string         `json:"deviation,omitempty"`
	Suppressions           int            `json:"suppressions"`
	UBLedger               string         `json:"ub_ledger,omitempty"`
	Limitations            []string       `json:"limitations"`
	Summary                map[string]int `json:"summary"`
	Rows                   []Row          `json:"rows"`
	SupplementalDirectives []Row          `json:"supplemental_directives,omitempty"`
}

// Inputs are the facts a GCS is built from. Report is the slice's fast
// verify report (nil when none could be produced, e.g. a deviation stopped
// the manifest loader). Deviation is the loader's T-L0-DEVIATION-FORBIDDEN
// message, if any.
type Inputs struct {
	Slice         string
	Compliance    string
	ForeignExempt bool
	ReportFrom    string
	Table         *misra.Table
	Coverage      *misra.Coverage
	Tier0         map[string]misra.Resolved
	Own           []misra.OwnFinding
	Report        *diag.Report
	Deviation     string
	UB            *misra.UBLedger // optional: links the UB ledger (CP 2.15)

	// Directives is docs/misra/directives.json (CP 2.18): the owner and the
	// evidence kind of every C90 directive. Optional: without it a directive
	// keeps its coverage status and its coverage owner.
	Directives *misra.Directives

	// Review is the slice's .tartarus-review.json (nil when the slice has no
	// attestation) and ReviewStale lists the directive ids whose recorded
	// Covers no longer match the slice content (CP 2.17).
	Review      *contract.Review
	ReviewStale []string
}

// Build classifies every coverage row (one per C90 guideline).
func Build(in Inputs) GCS {
	if in.Compliance == contract.ComplianceC23Strict {
		g := GCS{
			Schema:      1,
			Standard:    "MISRA C:2025 (none: c23_strict is outside MISRA C:2025 scope)",
			Claim:       "none",
			Slice:       in.Slice,
			Report:      in.ReportFrom,
			Limitations: Limitations(),
			Summary:     map[string]int{},
			Rows:        []Row{},
		}
		for _, s := range Statuses {
			g.Summary[s] = 0
		}
		return g
	}
	if in.Directives == nil {
		// The embedded table always exists; a nil field means "the default".
		if d, err := misra.LoadDirectives(); err == nil {
			in.Directives = d
		}
	}
	g := GCS{
		Schema: 1, Standard: "MISRA C:2025 (C90 subset)", Slice: in.Slice,
		Report: in.ReportFrom, Deviation: in.Deviation,
		Limitations: Limitations(),
		Summary:     map[string]int{},
	}
	if in.UB != nil {
		g.UBLedger = UBSummary(in.UB)
	}
	for _, s := range Statuses {
		g.Summary[s] = 0
	}
	var diags []diag.Diagnostic
	gates := map[string]bool{}
	if in.Report != nil {
		diags = in.Report.Diagnostics
		toolErr := map[string]bool{}
		for _, d := range diags {
			if isToolError(d) {
				toolErr[d.Gate] = true
			}
		}
		for _, gr := range in.Report.Gates {
			// A gate is evidence when it ran to completion: it passed, or it
			// failed only on findings (which mark their own guidelines).
			gates[gr.Name] = gr.Status == diag.StatusPass ||
				(gr.Status == diag.StatusFail && !toolErr[gr.Name] && gateHasFinding(gr.Name, diags))
		}
	}
	for _, d := range diags {
		if d.RuleID == "T-L1-SUPPRESSION" {
			g.Suppressions++
		}
	}
	stale := map[string]bool{}
	for _, id := range in.ReviewStale {
		stale[id] = true
	}
	own := map[string][]misra.OwnFinding{}
	for _, f := range in.Own {
		own[f.Guideline] = append(own[f.Guideline], f)
	}
	for _, cr := range in.Coverage.Rows {
		gl, hasGL := in.Table.Lookup(cr.ID)
		// Tier 0 GCS is the C90 guideline summary (173 rows); non-C90
		// guidelines are tracked in coverage.json for explain --misra and
		// per-dialect floor reports, while cross-tier enforced directives
		// (such as Dir 5.3, CP 9.13) surface in SupplementalDirectives.
		supplemental := hasGL && !gl.AppliesTo.C90
		if supplemental {
			if gl.Kind != "directive" || cr.Status != misra.StatusEnforced ||
				in.Directives == nil || in.ForeignExempt || contract.IsCxxTier(in.Compliance) {
				continue
			}
			dr, ok := in.Directives.Row(cr.ID)
			if !ok || dr.Status != misra.StatusEnforced ||
				!slices.Contains(cr.EnforcingRuleIDs, dr.Artifact) {
				continue
			}
			doc, ok := diag.LookupRule(dr.Artifact)
			if !ok || doc.Claim != diag.ClaimTartarus ||
				!slices.Contains(doc.Dialects, "c89") ||
				!slices.Contains(doc.Guidelines, cr.ID) {
				continue
			}
		}
		r := Row{ID: cr.ID, EvidenceKind: append([]string{}, cr.EvidenceKind...), Evidence: []string{}}
		if hasGL {
			r.Kind = gl.Kind
		}
		res := in.Tier0[cr.ID]
		r.OriginalCategory, r.Tier0Category = res.Original, res.Tier0
		if supplemental {
			r.OriginalCategory = gl.Category
			r.Tier0Category = ""
			r.CoverageStatus = cr.Status
		}
		if res.Tier0 == misra.CatDisapplied {
			r.ReplacedBy = disappliedReplacement(res, cr)
		}
		r.Status, r.Evidence, r.OwnerCheckpoint = classify(cr, r.Kind, res, diags, gates, own[cr.ID])
		id, isDir := strings.CutPrefix(cr.ID, "Dir ")
		isDir = isDir && r.Kind == "directive"
		drow, hasDir := misra.DirectiveRow{}, false
		if isDir && in.Directives != nil {
			drow, hasDir = in.Directives.Row(cr.ID)
		}
		switch {
		case isDir && contract.IsReviewDirective(id) && r.Status != StatusDisapplied:
			// A review directive (CP 2.17) is compliant only with a fresh
			// attestation, whether or not the slice has one.
			reviewRow(&r, id, in.Review, stale[id])
			if id == "4.2" {
				seen := make(map[string]bool)
				for _, lane := range lanes.All() {
					for _, src := range lane.CycleSources {
						// Only assembly needs Dir 4.2 review; C cycle
						// sources are checked like any runtime C.
						if seen[src] || !(strings.HasSuffix(src, ".S") || strings.HasSuffix(src, ".s") || strings.HasSuffix(src, ".asm")) {
							continue
						}
						seen[src] = true
						r.Evidence = append(r.Evidence, "runtime assembly for review: arch/"+src)
					}
				}
			}
		case hasDir && drow.Status == misra.StatusEnforced && cr.Status == misra.StatusEnforced:
			// Enforcement describes coverage. Keep the independent slice verdict,
			// including a finding or missing gate evidence.
			r.OwnerCheckpoint = drow.OwnerCheckpoints[0]
			r.Evidence = append(r.Evidence, "enforced by "+drow.Artifact)
		case hasDir && drow.Status == misra.StatusUnenforced:
			r.Status = StatusUnenforced
			r.OwnerCheckpoint = drow.OwnerCheckpoints[0]
			r.Evidence = []string{fmt.Sprintf("unenforced (owner %s): %s", drow.OwnerCheckpoints[0], drow.Note)}
		case hasDir && (r.Status == StatusUnenforced || r.Status == StatusEvidenceMissing):
			// Missing evidence, whoever the card says supplies it.
			r.OwnerCheckpoint = drow.OwnerCheckpoints[0]
		}
		if supplemental {
			g.SupplementalDirectives = append(g.SupplementalDirectives, r)
			continue
		}
		g.Summary[r.Status]++
		g.Rows = append(g.Rows, r)
	}
	return g
}

// reviewRow applies a slice's review attestation to one of the six
// non-mechanical directives (CP 2.17): fresh means compliant with evidence
// kind review; stale or absent means evidence-missing, never a silent pass.
func reviewRow(r *Row, id string, rev *contract.Review, isStale bool) {
	r.EvidenceKind = []string{misra.EvidenceReview}
	var e contract.ReviewEntry
	ok := false
	if rev != nil {
		e, ok = rev.Directives[id]
	}
	switch {
	case ok && isStale:
		r.Status = StatusEvidenceMissing
		r.Evidence = []string{reviewStaleRuleID + ": the attestation's covers hashes no longer match the slice; re-run tartarus review"}
		if r.OwnerCheckpoint == "" {
			r.OwnerCheckpoint = reviewOwner
		}
	case ok:
		r.Status = StatusCompliant
		r.Evidence = []string{fmt.Sprintf("review: %s (reviewer %s, %s)", e.Evidence, e.Reviewer, e.Date)}
		r.OwnerCheckpoint = ""
	default:
		r.Status = StatusEvidenceMissing
		r.Evidence = []string{"no review attestation for Dir " + id + ": run tartarus review <dir> --directive " + id}
		if r.OwnerCheckpoint == "" {
			r.OwnerCheckpoint = reviewOwner
		}
	}
}

func disappliedReplacement(res misra.Resolved, cr misra.CoverageRow) string {
	if res.ReplacedBy != "" {
		return res.ReplacedBy
	}
	return cr.ReplacedBy
}

func classify(cr misra.CoverageRow, kind string, res misra.Resolved, diags []diag.Diagnostic,
	gates map[string]bool, own []misra.OwnFinding) (string, []string, string) {
	if res.Tier0 == misra.CatDisapplied {
		ev := "GRP: Disapplied"
		repl := disappliedReplacement(res, cr)
		switch {
		case res.Scope != "" && repl != "":
			ev += " (scope: " + res.Scope + "; replaced by " + repl + ")"
		case res.Scope != "":
			ev += " (scope: " + res.Scope + ")"
		case repl != "":
			ev += " (replaced by " + repl + ")"
		}
		return StatusDisapplied, []string{ev}, ""
	}
	var found []string
	for _, d := range diags {
		if isToolError(d) || d.RuleID == "T-L1-SUPPRESSION" {
			continue // counted as missing evidence / suppression, not a finding
		}
		if matchesGuideline(d.RuleID, cr) {
			loc := d.RuleID
			if d.File != "" {
				loc = fmt.Sprintf("%s at %s:%d", d.RuleID, d.File, d.Line)
			}
			found = append(found, "slice: "+loc)
		}
	}
	owner := cr.OwnerCheckpoint
	for _, f := range own {
		found = append(found, fmt.Sprintf("own-findings: %s:%d", f.File, f.Line))
		if owner == "" {
			owner = f.OwnerCheckpoint
		}
	}
	if len(found) > 0 {
		sort.Strings(found)
		return StatusFinding, dedupe(found), owner
	}
	if kind == "directive" && cr.Status != misra.StatusEnforced {
		// Build fills the owner from docs/misra/directives.json (CP 2.18).
		return StatusEvidenceMissing, ruleEvidence(cr), owner
	}
	if cr.Status != misra.StatusEnforced {
		return StatusUnenforced, ruleEvidence(cr), owner
	}
	// Enforced: compliant only with passing evidence on this slice, i.e.
	// every layer that enforces the guideline ran and passed.
	needed, unknown := enforcingGates(cr.EnforcingRuleIDs)
	if len(unknown) > 0 {
		return StatusUnenforced, append(ruleEvidence(cr), "no gate known for "+strings.Join(unknown, ", ")), owner
	}
	if len(needed) == 0 {
		return StatusUnenforced, append(ruleEvidence(cr), "no enforcing rule recorded"), owner
	}
	var missing []string
	for _, gate := range needed {
		if !gates[gate] {
			missing = append(missing, gate)
		}
	}
	if len(missing) > 0 {
		ev := ruleEvidence(cr)
		ev = append(ev, "no completed "+strings.Join(missing, ", ")+" in the report")
		return StatusUnenforced, ev, owner
	}
	return StatusCompliant, ruleEvidence(cr), ""
}

// isToolError reports a diagnostic that says a tool did not complete, so its
// gate is no evidence for any guideline: by its class (CP 9.13h), and by its
// name for a report that carries no class.
func isToolError(d diag.Diagnostic) bool {
	if d.FaultClass == diag.FaultInfrastructure || d.FaultClass == diag.FaultTimeout {
		return true
	}
	for _, suf := range []string{"-ERROR", "-PARSE", "-TMP", "-TIMEOUT", "-MISSING"} {
		if strings.HasSuffix(d.RuleID, suf) {
			return true
		}
	}
	return false
}

func gateHasFinding(gate string, diags []diag.Diagnostic) bool {
	for _, d := range diags {
		if d.Gate == gate {
			return true
		}
	}
	return false
}

// ruleEvidence is the coverage evidence: enforcing rule IDs and fixture.
func ruleEvidence(cr misra.CoverageRow) []string {
	ev := append([]string{}, cr.EnforcingRuleIDs...)
	if cr.Fixture != "" {
		ev = append(ev, cr.Fixture)
	}
	return ev
}

// matchesGuideline reports whether a diagnostic is a finding of the row's
// guideline: its MISRA output ID names the guideline, or it is one of the
// row's enforcing rules (exact, or a "PREFIX-*" pattern).
func matchesGuideline(ruleID string, cr misra.CoverageRow) bool {
	if g, ok := diag.MisraGuideline(ruleID); ok && g == cr.ID {
		return true
	}
	for _, e := range cr.EnforcingRuleIDs {
		if p, ok := strings.CutSuffix(e, "*"); ok {
			if strings.HasPrefix(ruleID, p) && !strings.HasPrefix(ruleID, "T-MISRA-") {
				return true
			}
		} else if e == ruleID && !strings.HasPrefix(e, "T-MISRA-") {
			return true
		}
	}
	return false
}

// enforcingGates maps enforcing rule IDs to the gates that emit them; an ID
// with no known gate is returned in unknown (never treated as evidence).
func enforcingGates(ids []string) (gates, unknown []string) {
	set := map[string]bool{}
	for _, id := range ids {
		g := gateFor(id)
		if g == "" {
			unknown = append(unknown, id)
			continue
		}
		set[g] = true
	}
	for g := range set {
		gates = append(gates, g)
	}
	sort.Strings(gates)
	return gates, unknown
}

// gateFor is the verify gate that reports a rule ID (a trailing "*" is a
// family such as T-CLANG-*), or "" when no gate is known.
func gateFor(id string) string {
	id = strings.TrimSuffix(id, "*")
	switch {
	case strings.HasPrefix(id, "T-MISRA-"), strings.HasPrefix(id, "T-CPPCHECK-"):
		return "L1-cppcheck-misra"
	case id == "T-C23-FORWARD":
		return "L1-c23-forward"
	case strings.HasPrefix(id, "T-GCC-"):
		return "L1-gcc"
	case strings.HasPrefix(id, "T-CLANG-TIDY"):
		return "L1-clang-tidy"
	case strings.HasPrefix(id, "T-CLANG-"):
		return "L1-clang"
	case id == "T-L1-SUPPRESSION":
		return "L1-no-suppress"
	case strings.HasPrefix(id, "T-L1-ASM-"):
		return "L1-asm-isolation" // CP 3.4
	case strings.HasPrefix(id, "T-L1-"), strings.HasPrefix(id, "T-M25-"):
		if _, ok := diag.LookupRule(id); ok {
			return "L1-tartarus-lint"
		}
		return ""
	}
	for _, l := range []string{"L2", "L3", "L4", "L5"} {
		if name, ok := strings.CutPrefix(id, "T-"+l+"-"); ok && name != "" {
			if _, known := diag.LookupRule(id); known {
				return l + "-" + strings.ToLower(name)
			}
		}
	}
	return ""
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// ExitCode is the audit's exit status: 1 for a Tier 0 deviation or an
// unrecorded suppression; with strict, also for any guideline that is not
// compliant or Disapplied. 0 otherwise.
func (g GCS) ExitCode(strict bool) int {
	if g.Deviation != "" || g.Suppressions > 0 {
		return 1
	}
	if strict && (g.Summary[StatusFinding]+g.Summary[StatusUnenforced]+g.Summary[StatusEvidenceMissing]) > 0 {
		return 1
	}
	if strict {
		for _, r := range g.SupplementalDirectives {
			if r.Status != StatusCompliant && r.Status != StatusDisapplied {
				return 1
			}
		}
	}
	return 0
}

// WriteText prints the counts and the full table for people.
func (g GCS) WriteText(w io.Writer) {
	fmt.Fprintf(w, "Guideline Compliance Summary: %s (%s)\n", g.Slice, g.Standard)
	if g.Report != "" {
		fmt.Fprintf(w, "Evidence: %s\n", g.Report)
	}
	if g.Deviation != "" {
		fmt.Fprintf(w, "DEVIATION (T-L0-DEVIATION-FORBIDDEN): %s\n", g.Deviation)
	}
	if g.UBLedger != "" {
		fmt.Fprintf(w, "Undefined behaviour: %s\n", g.UBLedger)
	}
	if g.Suppressions > 0 {
		fmt.Fprintf(w, "SUPPRESSIONS (T-L1-SUPPRESSION): %d\n", g.Suppressions)
	}
	WriteLimitations(w, g.Limitations)
	total := 0
	for _, s := range Statuses {
		fmt.Fprintf(w, "  %-18s %3d\n", s, g.Summary[s])
		total += g.Summary[s]
	}
	fmt.Fprintf(w, "  %-18s %3d\n\n", "total", total)
	fmt.Fprintf(w, "%-10s %-10s %-10s %-18s %-6s %-26s %s\n", "ID", "ORIGINAL", "TIER 0", "STATUS", "OWNER", "EVIDENCE KIND", "EVIDENCE")
	for _, r := range g.Rows {
		fmt.Fprintf(w, "%-10s %-10s %-10s %-18s %-6s %-26s %s\n", r.ID, r.OriginalCategory, r.Tier0Category,
			r.Status, r.OwnerCheckpoint, strings.Join(r.EvidenceKind, ","), strings.Join(r.Evidence, "; "))
	}
	if len(g.SupplementalDirectives) != 0 {
		fmt.Fprintln(w, "\nSupplemental directives (outside C90 totals)")
		for _, r := range g.SupplementalDirectives {
			fmt.Fprintf(w, "%-10s %-10s %-10s %-18s %-6s %-26s %s\n", r.ID, r.OriginalCategory, r.CoverageStatus,
				r.Status, r.OwnerCheckpoint, strings.Join(r.EvidenceKind, ","), strings.Join(r.Evidence, "; "))
		}
	}
}
