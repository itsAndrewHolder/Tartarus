package gates

// CP 4.12 (D13, U12): `tartarus migrate` — line-level, tier-aware migration
// planning with the shrink-only TierRatchet, plus the read-only C++/GNU
// extraction blueprint. Nothing here writes a file except ApplyMigrateEdits and
// PromoteSliceMetadata, and the latter always hands back a rollback closure.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/fix"
)

const (
	// MigratePhase is the report phase every migrate report carries.
	MigratePhase = "migrate"

	// MigrateManifestGate is the gate name for manifest/tier findings.
	MigrateManifestGate = "L0-manifest"

	// MigrateEditRuleID is the synthetic rule id used for per-line edit findings
	// (no other rule may be invented: unregistered "T-..." ids are forbidden).
	MigrateEditRuleID = "migrate-edit"

	// These name the machine fixes.
	migrateLineCommentFixID  = "migrate-line-comment"
	migrateHoistDeclFixID    = "migrate-hoist-decl"
	migrateLinkageGuardFixID = "migrate-linkage-guard"
)

// MigrateEdit is one line-level remediation the target tier requires.
type MigrateEdit struct {
	File        string `json:"file"`
	Line        int    `json:"line"`
	EndLine     int    `json:"end_line,omitempty"`
	Feature     string `json:"feature"`
	FeatureFlag uint32 `json:"feature_flag,omitempty"`
	FixID       string `json:"fix_id,omitempty"`
	Action      string `json:"action"`
	AutoFixable bool   `json:"auto_fixable"`
	Applied     bool   `json:"applied,omitempty"`
	Snippet     string `json:"snippet,omitempty"`
}

// ExtractableFunction is one C++/GNU function body that already compiles as
// strict C89 and can therefore move into the portable core slice verbatim.
type ExtractableFunction struct {
	Name      string `json:"name"`
	Signature string `json:"signature"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	EndLine   int    `json:"end_line"`
	Lines     int    `json:"lines"`
	Compiler  string `json:"compiler"`
}

// ExtractBlueprint is the read-only plan for collapsing portable kernels out of
// a C++/GNU slice into a Tier 0 `portable` core slice consumed through a .hpp.
type ExtractBlueprint struct {
	SiblingSlice    string   `json:"sibling_slice"`
	SiblingTier     string   `json:"sibling_tier"`
	SiblingHeader   string   `json:"sibling_header"`
	SiblingHpp      string   `json:"sibling_hpp"`
	SiblingSource   string   `json:"sibling_source"`
	SiblingManifest string   `json:"sibling_manifest"`
	ReparentSlice   string   `json:"reparent_slice"`
	ReparentTier    string   `json:"reparent_tier"`
	AddedDep        string   `json:"added_dep"`
	LegalUnderU9    bool     `json:"legal_under_u9"`
	TierRegression  bool     `json:"tier_regression"`
	Steps           []string `json:"steps"`
}

// MigrateReport is the structured `tartarus migrate` report.
type MigrateReport struct {
	ReportSchema         int                   `json:"report_schema"`
	Status               string                `json:"status"`
	Phase                string                `json:"phase"`
	Slice                string                `json:"slice"`
	FromTier             string                `json:"from_tier"`
	ToTier               string                `json:"to_tier"`
	DryRun               bool                  `json:"dry_run"`
	Extract              bool                  `json:"extract,omitempty"`
	Applied              bool                  `json:"applied"`
	Promoted             bool                  `json:"promoted"`
	Blockers             int                   `json:"blockers"`
	PortableRatio        float64               `json:"portable_ratio"`
	PortableRatioBefore  float64               `json:"portable_ratio_before"`
	PortableRatioDelta   float64               `json:"portable_ratio_delta"`
	TierRatchetFile      string                `json:"tier_ratchet_file,omitempty"`
	TierRatchetBest      string                `json:"tier_ratchet_best,omitempty"`
	Edits                []MigrateEdit         `json:"edits"`
	Skipped              []string              `json:"skipped,omitempty"`
	Diff                 string                `json:"diff,omitempty"`
	ExtractableFunctions []ExtractableFunction `json:"extractable_functions,omitempty"`
	NonExtractableCount  int                   `json:"non_extractable_count,omitempty"`
	ExtractBlueprint     *ExtractBlueprint     `json:"extract_blueprint,omitempty"`
	Reverify             *diag.Report          `json:"reverify,omitempty"`
	Diagnostics          []diag.Diagnostic     `json:"diagnostics,omitempty"`
}

// MigrateOptions are the knobs of both migrate lanes.
type MigrateOptions struct {
	ToTier  string
	DryRun  bool
	Extract bool
	Version string
}

// migrateLockedFiles is the minimal lock set: a migrate edit may never rewrite
// the contract files themselves.
func migrateLockedFiles() map[string]bool {
	return map[string]bool{
		contract.LockFilename:        true,
		contract.StateFilename:       true,
		contract.TierRatchetFilename: true,
		contract.ManifestFilename:    true,
	}
}

func isAsmPath(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".s") || strings.HasSuffix(l, ".asm")
}

// migrateFiles returns the deduplicated, ordered file list a plan scans.
func migrateFiles(m *contract.Manifest) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if strings.TrimSpace(p) == "" || isAsmPath(p) {
			return
		}
		key := filepath.ToSlash(filepath.Clean(p))
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	add(m.Header)
	for _, s := range m.AllSources() {
		add(s)
	}
	for _, t := range m.Tests {
		add(t)
	}
	sort.Strings(out)
	return out
}

// portableRatioBefore is the fraction of source lines that already sit in a
// portable slice (0 lines is reported as 0.0, a portable slice as 1.0).
func portableRatioBefore(dir string, m *contract.Manifest) float64 {
	total := 0
	seen := map[string]bool{}
	for _, f := range append([]string{m.Header}, append(m.AllSources(), m.GeneratedHeaders()...)...) {
		f = filepath.ToSlash(filepath.Clean(f))
		if f == "." || f == "" || seen[f] || isAsmPath(f) {
			continue
		}
		seen[f] = true
		total += countFileLines(filepath.Join(dir, filepath.FromSlash(f)))
	}
	if total == 0 {
		return 0
	}
	if m.EffectiveCompliance() == contract.CompliancePortable {
		return 1.0
	}
	return 0.0
}

func countFileLines(path string) int {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return 0
	}
	s := strings.TrimSuffix(string(b), "\n")
	return len(strings.Split(s, "\n"))
}

// c89Target reports whether the target tier forbids mixed declarations.
func c89Target(toTier string) bool {
	return toTier == contract.CompliancePortable || toTier == contract.ComplianceC89LP64
}

// disallowedFlags returns the t_cscan feature bits the target tier forbids.
// Each C/C++ standard tier allows the constructs standardized in that edition
// and forbids later-standard, GNU, foreign-OS, and C++ constructs accordingly.
func disallowedFlags(toTier string) uint32 {
	const c99 = featLineComment | featStdintStdbool | featInlineRestrict | featDesignatedInit
	const c11 = featStaticAssertKW | featC11ThreadsAtomics
	const c23 = featC23KW
	const gnuExt = featGNUAttr | featGNUBuiltin | featGNUTypeof | featGNUPragmaOnce | featGNUAsm
	const foreign = featPOSIXHdr | featWin32Hdr | featIconvLocale | featPthreadHdr | featSignalHdr
	const cpp = featCppHdr | featCppKW | featCppScopeOp
	switch toTier {
	case contract.CompliancePortable, contract.ComplianceC89LP64:
		return c99 | c11 | c23 | gnuExt | foreign | cpp
	case contract.ComplianceC99Strict:
		return c11 | c23 | gnuExt | foreign | cpp
	case contract.ComplianceC11Strict, contract.ComplianceC17Strict:
		return c23 | gnuExt | foreign | cpp
	case contract.ComplianceC23Strict:
		return gnuExt | foreign | cpp
	case contract.ComplianceGNU99Linux, contract.ComplianceGNU11Linux, contract.ComplianceGNU17Linux:
		return cpp
	case contract.ComplianceGNU11Kernel:
		return foreign | cpp
	case contract.ComplianceCxx17Strict, contract.ComplianceCxx20Strict, contract.ComplianceCxx23Strict:
		return gnuExt | foreign
	case contract.ComplianceGnuxx17Linux, contract.ComplianceGnuxx20Linux, contract.ComplianceGnuxx23Linux:
		return 0
	default:
		return c99 | c11 | c23 | gnuExt | foreign | cpp
	}
}

// featureName renders a single flag as the cscan feature name.
func featureName(flag uint32) string {
	switch flag {
	case featLineComment:
		return "featLineComment"
	case featStdintStdbool:
		return "featStdintStdbool"
	case featInlineRestrict:
		return "featInlineRestrict"
	case featStaticAssertKW:
		return "featStaticAssertKW"
	case featC11ThreadsAtomics:
		return "featC11ThreadsAtomics"
	case featDesignatedInit:
		return "featDesignatedInit"
	case featC23KW:
		return "featC23KW"
	case featGNUAttr:
		return "featGNUAttr"
	case featGNUBuiltin:
		return "featGNUBuiltin"
	case featGNUTypeof:
		return "featGNUTypeof"
	case featGNUPragmaOnce:
		return "featGNUPragmaOnce"
	case featGNUAsm:
		return "featGNUAsm"
	case featPOSIXHdr:
		return "featPOSIXHdr"
	case featWin32Hdr:
		return "featWin32Hdr"
	case featIconvLocale:
		return "featIconvLocale"
	case featPthreadHdr:
		return "featPthreadHdr"
	case featSignalHdr:
		return "featSignalHdr"
	case featCppHdr:
		return "featCppHdr"
	case featCppKW:
		return "featCppKW"
	case featCppScopeOp:
		return "featCppScopeOp"
	default:
		return "feature"
	}
}

// featureOrder is the stable order edits are sorted and reported in.
var featureOrder = []uint32{
	featLineComment, featStdintStdbool, featInlineRestrict, featStaticAssertKW,
	featC11ThreadsAtomics, featDesignatedInit, featC23KW, featGNUAttr, featGNUBuiltin,
	featGNUTypeof, featGNUPragmaOnce, featGNUAsm, featPOSIXHdr, featWin32Hdr,
	featIconvLocale, featPthreadHdr, featSignalHdr, featCppHdr, featCppKW, featCppScopeOp,
}

// scanLine is one comment/string-aware view of a source line.
type scanLine struct {
	raw     string // original line without trailing newline
	code    string // the line with comments blanked out (literals intact)
	mask    string // code with string/char literal interiors blanked to spaces
	comment string // the // trailing comment text (empty when none)
	lcCol   int    // 0-based byte offset of // in raw (-1 when none)
	hasLC   bool   // the line carries a // comment
}

// scanLines strips // and /* */ comments while respecting string and character
// literals, so a migrate edit never fires inside a comment or a string.
func scanLines(text string) []scanLine {
	raw := strings.Split(text, "\n")
	out := make([]scanLine, len(raw))
	inBlock := false
	for i, line := range raw {
		var code strings.Builder
		var mask strings.Builder
		sl := scanLine{raw: line, lcCol: -1}
		j := 0
		for j < len(line) {
			c := line[j]
			if inBlock {
				if c == '*' && j+1 < len(line) && line[j+1] == '/' {
					inBlock = false
					j += 2
					continue
				}
				j++
				continue
			}
			if c == '"' || c == '\'' {
				quote := c
				code.WriteByte(c)
				mask.WriteByte(c)
				j++
				for j < len(line) {
					code.WriteByte(line[j])
					if line[j] == '\\' && j+1 < len(line) {
						code.WriteByte(line[j+1])
						mask.WriteString("  ")
						j += 2
						continue
					}
					if line[j] == quote {
						mask.WriteByte(quote)
						j++
						break
					}
					mask.WriteByte(' ')
					j++
				}
				continue
			}
			if c == '/' && j+1 < len(line) {
				if line[j+1] == '/' {
					sl.lcCol = j
					sl.comment = line[j+2:]
					sl.hasLC = true
					break
				}
				if line[j+1] == '*' {
					inBlock = true
					j += 2
					continue
				}
			}
			code.WriteByte(c)
			mask.WriteByte(c)
			j++
		}
		sl.code = code.String()
		sl.mask = mask.String()
		out[i] = sl
	}
	return out
}

// sanitizeLineComment turns a // comment body into a safe /* ... */ body.
func sanitizeLineComment(body string) string {
	s := strings.TrimRight(body, " \t\r")
	s = strings.ReplaceAll(s, "*/", "* /")
	return s
}

// declaration is one local declaration candidate found inside a block.
type declaration struct {
	line     int    // 1-based declaration line
	declHead string // "<type> <declarator>" before any "="
	name     string // declared identifier
	expr     string // initializer expression ("" for an uninitialized decl)
	plain    bool   // mechanically hoistable
	reason   string // why a complex declaration is not mechanically hoistable
	snippet  string
}

// localDeclHints are the local declaration keyword prefixes a migration hoists.
var localDeclHints = []string{
	"const", "static", "volatile", "register", "struct", "enum", "union",
	"t_u8", "t_u16", "t_u32", "t_u64", "t_i8", "t_i16", "t_i32", "t_i64",
	"t_bool", "t_size", "t_ptr", "t_q15", "t_q31", "int", "unsigned", "signed", "char", "short",
	"long", "float", "double", "void", "size_t", "uint8_t", "uint16_t",
	"uint32_t", "uint64_t", "int8_t", "int16_t", "int32_t", "int64_t", "bool",
}

// looksLikeDecl reports whether the trimmed code line starts a declaration.
func looksLikeDecl(code string) bool {
	t := strings.TrimSpace(code)
	if t == "" {
		return false
	}
	for _, kw := range localDeclHints {
		if t == kw || strings.HasPrefix(t, kw+" ") || strings.HasPrefix(t, kw+"\t") || strings.HasPrefix(t, kw+"*") {
			return true
		}
	}
	return false
}

// findAssignEq returns the byte offset of the first standalone '=' assignment
// operator in s (ignoring '==', '!=', '<=', '>='), or -1 if none exists.
func findAssignEq(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != '=' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '=' {
			i++
			continue
		}
		if i > 0 && (s[i-1] == '!' || s[i-1] == '<' || s[i-1] == '>' || s[i-1] == '=') {
			continue
		}
		return i
	}
	return -1
}

// parseLocalDecl classifies a candidate declaration line.
func parseLocalDecl(line int, sl scanLine) (declaration, bool) {
	code := strings.TrimSpace(sl.code)
	if !looksLikeDecl(code) || !strings.HasSuffix(code, ";") {
		return declaration{}, false
	}
	snippet := code
	if sl.hasLC {
		snippet = code + " //" + strings.TrimSpace(sl.comment)
	}
	d := declaration{line: line, snippet: snippet}
	body := strings.TrimSpace(strings.TrimSuffix(code, ";"))
	lhs := body
	if eq := findAssignEq(body); eq >= 0 {
		lhs = strings.TrimSpace(body[:eq])
		d.expr = strings.TrimSpace(body[eq+1:])
	}
	if strings.HasPrefix(lhs, "const ") || strings.HasPrefix(lhs, "static ") ||
		strings.Contains(lhs, "[") || strings.Contains(lhs, ",") ||
		strings.Contains(lhs, "(") || strings.HasPrefix(d.expr, "{") {
		d.reason = "complex declaration (const/static/array/multi-declarator/brace-init)"
		return d, true
	}
	fields := strings.Fields(lhs)
	if len(fields) < 2 {
		d.reason = "declaration has no single declarator"
		return d, true
	}
	name := fields[len(fields)-1]
	name = strings.TrimPrefix(name, "*")
	if name == "" || strings.ContainsAny(name, "*[]()") {
		d.reason = "declarator is not a plain identifier"
		return d, true
	}
	d.declHead = lhs
	d.name = name
	d.plain = true
	return d, true
}

// indentOf returns the leading whitespace of s.
func indentOf(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func sortEdits(edits []MigrateEdit) {
	rank := map[uint32]int{}
	for i, f := range featureOrder {
		rank[f] = i
	}
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].File != edits[j].File {
			return edits[i].File < edits[j].File
		}
		if edits[i].Line != edits[j].Line {
			return edits[i].Line < edits[j].Line
		}
		return rank[edits[i].FeatureFlag] < rank[edits[j].FeatureFlag]
	})
}

// PlanMigrate computes the migration plan toward opts.ToTier. The target tier
// must not be weaker than the manifest tier or than the recorded tier ratchet.
func PlanMigrate(dir string, m *contract.Manifest, opts MigrateOptions) (MigrateReport, fix.Plan, error) {
	fromTier := ""
	if m != nil {
		fromTier = m.EffectiveCompliance()
	}
	rep := MigrateReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusPass,
		Phase:        MigratePhase,
		ToTier:       opts.ToTier,
		FromTier:     fromTier,
		DryRun:       opts.DryRun,
		Extract:      opts.Extract,
		Edits:        []MigrateEdit{},
	}
	if m != nil {
		rep.Slice = m.Name
	}
	if contract.TierRatchetExists(dir) {
		rep.TierRatchetFile = contract.TierRatchetFilename
	}
	var plan fix.Plan
	if m == nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", Message: "migrate needs a loaded manifest",
		})
		return rep, plan, fmt.Errorf("migrate: no manifest")
	}
	if !contract.ValidCompliance(opts.ToTier) {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", File: contract.ManifestFilename,
			Message: fmt.Sprintf("migrate --to %q is not one of the sixteen compliance tiers", opts.ToTier),
		})
		return rep, plan, fmt.Errorf("migrate: invalid target tier %q", opts.ToTier)
	}

	// Shrink-only: never plan a migration toward a weaker tier.
	regressed := contract.IsTierWeaker(opts.ToTier, m.EffectiveCompliance())
	tr, trErr := contract.LoadTierRatchet(dir)
	if trErr != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: contract.TierRegressionRuleID,
			Severity: "error", File: contract.TierRatchetFilename, Message: trErr.Error(),
		})
		return rep, plan, trErr
	}
	if tr != nil {
		rep.TierRatchetBest = tr.BestTier
		if contract.IsTierWeaker(opts.ToTier, tr.BestTier) {
			regressed = true
		}
	}
	if regressed {
		best := m.EffectiveCompliance()
		if tr != nil && !contract.IsTierWeaker(tr.BestTier, best) {
			best = tr.BestTier
		}
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: contract.TierRegressionRuleID,
			Severity: "error", File: contract.ManifestFilename,
			Message: fmt.Sprintf("migrate --to %q is weaker than the recorded best tier %q: the tier ratchet is shrink-only", opts.ToTier, best),
			Hint:    "migrate strictly upward, or keep the recorded tier.",
		})
		return rep, plan, nil
	}

	rep.PortableRatioBefore = portableRatioBefore(dir, m)
	rep.PortableRatio = rep.PortableRatioBefore
	disallowed := disallowedFlags(opts.ToTier)
	mixed := c89Target(opts.ToTier)

	var syn diag.Report
	syn.ReportSchema = diag.ReportSchemaVersion
	syn.Status = diag.StatusPass
	syn.Phase = MigratePhase

	for _, rel := range migrateFiles(m) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		data, err := os.ReadFile(full)
		if err != nil {
			rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		lines := scanLines(string(data))
		hoistedLines := map[int]bool{}
		if mixed && isCSource(rel) {
			edits, fixes, skipped, hlines := planMixedDeclarations(full, rel, lines)
			rep.Edits = append(rep.Edits, edits...)
			rep.Skipped = append(rep.Skipped, skipped...)
			syn.Diagnostics = append(syn.Diagnostics, fixes...)
			hoistedLines = hlines
		}

		guardLines := map[int]bool{}
		if opts.ToTier == contract.CompliancePortable {
			edits, fixes := planLinkageGuards(full, rel, lines, guardLines)
			rep.Edits = append(rep.Edits, edits...)
			syn.Diagnostics = append(syn.Diagnostics, fixes...)
		}

		for i, sl := range lines {
			lineNo := i + 1
			if guardLines[lineNo] {
				continue
			}
			if sl.hasLC && disallowed&featLineComment != 0 && sl.lcCol >= 0 {
				body := sanitizeLineComment(sl.comment)
				e := MigrateEdit{
					File: rel, Line: lineNo, Feature: featureName(featLineComment),
					FeatureFlag: featLineComment, FixID: migrateLineCommentFixID,
					Action:      "Convert // line comment to a strict C89 /* ... */ comment.",
					AutoFixable: true, Snippet: strings.TrimSpace(sl.raw),
				}
				rep.Edits = append(rep.Edits, e)
				if !hoistedLines[lineNo] {
					endCol := len(strings.TrimRight(sl.raw, "\r")) + 1
					syn.Diagnostics = append(syn.Diagnostics, diag.Diagnostic{
						Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
						Severity: "warning", File: full, Line: lineNo,
						Message: e.Action,
						Fixes: []diag.Fix{{
							ID:            migrateLineCommentFixID,
							Applicability: diag.ApplicabilityMachine,
							Range:         diag.Range{StartLine: lineNo, StartCol: sl.lcCol + 1, EndLine: lineNo, EndCol: endCol},
							Replacement:   "/*" + body + " */",
						}},
					})
				}
			}

			// Remaining t_cscan feature lines (never inside extern "C" guards).
			code := strings.TrimSpace(sl.code)
			if code == "" || strings.HasPrefix(code, "extern \"C\"") ||
				strings.Contains(code, "__cplusplus") {
				continue
			}
			if flags := detectedFlags(sl.code, sl.mask) & disallowed; flags != 0 {
				for _, bit := range featureOrder {
					if bit == featLineComment || flags&bit == 0 {
						continue
					}
					checklist, _ := BuildRewriteChecklist(bit, 0)
					action := "Rewrite for the target tier."
					if len(checklist) > 0 {
						action = checklist[0]
					}
					rep.Edits = append(rep.Edits, MigrateEdit{
						File: rel, Line: lineNo, Feature: featureName(bit),
						FeatureFlag: bit, Action: action, AutoFixable: false,
						Snippet: strings.TrimSpace(code),
					})
				}
			}
		}
	}

	sortEdits(rep.Edits)

	plan = fix.Build(syn, dir, migrateLockedFiles())
	// Reconcile planned edits against fix.Build so any auto-fixable edit
	// dropped by fix.Build (e.g. overlap or locked file) is counted as a blocker.
	plannedLines := map[string]bool{}
	for _, pe := range plan.Edits {
		for ln := pe.Fix.Range.StartLine; ln <= pe.Fix.Range.EndLine; ln++ {
			plannedLines[fmt.Sprintf("%s:%d:%s", pe.File, ln, pe.Fix.ID)] = true
		}
	}
	for i := range rep.Edits {
		e := &rep.Edits[i]
		if !e.AutoFixable {
			rep.Blockers++
			continue
		}
		// Line-comment edits on a hoisted line are applied by the hoist fix itself.
		key := fmt.Sprintf("%s:%d:%s", e.File, e.Line, e.FixID)
		hoistKey := fmt.Sprintf("%s:%d:%s", e.File, e.Line, migrateHoistDeclFixID)
		if !plannedLines[key] && !(e.FixID == migrateLineCommentFixID && plannedLines[hoistKey]) {
			e.AutoFixable = false
			rep.Blockers++
		}
	}

	diff, err := plan.Diff(dir)
	if err != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", Message: err.Error(),
		})
		return rep, plan, err
	}
	rep.Diff = diff
	rep.Skipped = append(rep.Skipped, plan.Skipped...)
	return rep, plan, nil
}

// planLinkageGuards removes the C++ linkage guards of a slice that becomes
// portable (CP 9.13c): since CP 5.11 a Tier 0 file has none, and the .hpp that
// `tartarus export` generates carries the linkage. The usual three-line guard
// is a machine edit; any other use of __cplusplus or extern "C" is a blocker.
// covered receives the lines of the guards.
func planLinkageGuards(full, rel string, lines []scanLine, covered map[int]bool) ([]MigrateEdit, []diag.Diagnostic) {
	const action = `Delete the extern "C" guard: a Tier 0 file has no C++ linkage; C++ code includes the <slice>.hpp that tartarus export generates.`
	code := func(i int) string {
		if i >= len(lines) {
			return ""
		}
		c := strings.Join(strings.Fields(lines[i].code), " ")
		return strings.Replace(c, "# ", "#", 1)
	}
	var edits []MigrateEdit
	var fixes []diag.Diagnostic
	for i := range lines {
		n := i + 1
		if covered[n] {
			continue
		}
		opens := code(i) == "#ifdef __cplusplus" || code(i) == "#if defined(__cplusplus)"
		if opens && (code(i+1) == `extern "C" {` || code(i+1) == "}") && strings.HasPrefix(code(i+2), "#endif") && i+3 < len(lines) {
			end := i + 3 // the first line kept
			if i > 0 && strings.TrimSpace(lines[i-1].raw) == "" && strings.TrimSpace(lines[end].raw) == "" && end+1 < len(lines) {
				end++ // one blank line stays, not two
			}
			for l := n; l <= end; l++ {
				covered[l] = true
			}
			edits = append(edits, MigrateEdit{File: rel, Line: n, Feature: "linkage_guard", FixID: migrateLinkageGuardFixID,
				Action: action, AutoFixable: true, Snippet: strings.TrimSpace(lines[i+1].raw)})
			fixes = append(fixes, diag.Diagnostic{Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
				Severity: "warning", File: full, Line: n, Message: action,
				Fixes: []diag.Fix{{ID: migrateLinkageGuardFixID, Applicability: diag.ApplicabilityMachine,
					Range: diag.Range{StartLine: n, StartCol: 1, EndLine: end + 1, EndCol: 1}}}})
			continue
		}
		if strings.Contains(code(i), "__cplusplus") || strings.HasPrefix(code(i), `extern "C"`) {
			edits = append(edits, MigrateEdit{File: rel, Line: n, Feature: "linkage_guard", FixID: migrateLinkageGuardFixID,
				Action: action, Snippet: strings.TrimSpace(lines[i].raw)})
		}
	}
	return edits, fixes
}

// isCSource reports whether a path is a C source (not a header, not C++).
func isCSource(p string) bool {
	l := strings.ToLower(p)
	if isCppPath(l) {
		return false
	}
	return strings.HasSuffix(l, ".c")
}

// isCxxOrHeaderPath reports whether a path is a C++ source or header scanned
// by migrate --extract.
func isCxxOrHeaderPath(p string) bool {
	l := strings.ToLower(p)
	for _, ext := range []string{".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx", ".h"} {
		if strings.HasSuffix(l, ext) {
			return true
		}
	}
	return false
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// hasWord reports whether word appears as a standalone C/C++ identifier token in s.
func hasWord(s, word string) bool {
	if word == "" {
		return false
	}
	for idx := 0; idx < len(s); {
		pos := strings.Index(s[idx:], word)
		if pos < 0 {
			return false
		}
		start := idx + pos
		end := start + len(word)
		leftOK := start == 0 || !isIdentChar(s[start-1])
		rightOK := end == len(s) || !isIdentChar(s[end])
		if leftOK && rightOK {
			return true
		}
		idx = start + 1
	}
	return false
}

// hasDesignatedInit detects C99 designated initializers (`.field =` or `[idx] =`)
// inside a literal-masked code line.
func hasDesignatedInit(mask string) bool {
	for i := 0; i < len(mask); i++ {
		if mask[i] == '.' && i+1 < len(mask) && isIdentChar(mask[i+1]) {
			// Skip struct member access (`a.b =`): preceding non-space must be '{', ',', or '('
			prev := i - 1
			for prev >= 0 && (mask[prev] == ' ' || mask[prev] == '\t') {
				prev--
			}
			if prev >= 0 && (mask[prev] == '{' || mask[prev] == ',') {
				j := i + 1
				for j < len(mask) && isIdentChar(mask[j]) {
					j++
				}
				for j < len(mask) && (mask[j] == ' ' || mask[j] == '\t') {
					j++
				}
				if j < len(mask) && mask[j] == '=' && (j+1 >= len(mask) || mask[j+1] != '=') {
					return true
				}
			}
		}
	}
	return false
}

// detectedFlags maps the C99-C23/GNU/POSIX/C++ spellings of one code line to
// the t_cscan feature bits it would raise. Include headers match only on
// #include directives; keywords match on literal-masked tokens with word boundaries.
func detectedFlags(code, mask string) uint32 {
	var flags uint32
	trimmed := strings.TrimSpace(code)
	if strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "include") {
		inc := func(hdr string) bool {
			return strings.Contains(trimmed, "<"+hdr+">") || strings.Contains(trimmed, `"`+hdr+`"`)
		}
		if inc("stdint.h") || inc("stdbool.h") {
			flags |= featStdintStdbool
		}
		if inc("threads.h") || inc("stdatomic.h") {
			flags |= featC11ThreadsAtomics
		}
		if inc("unistd.h") || inc("fcntl.h") || inc("sys/stat.h") || inc("dirent.h") {
			flags |= featPOSIXHdr
		}
		if inc("windows.h") || inc("winbase.h") {
			flags |= featWin32Hdr
		}
		if inc("iconv.h") || inc("locale.h") {
			flags |= featIconvLocale
		}
		if inc("pthread.h") {
			flags |= featPthreadHdr
		}
		if inc("signal.h") {
			flags |= featSignalHdr
		}
		for _, chdr := range []string{
			"vector", "string", "algorithm", "memory", "iostream", "array",
			"optional", "variant", "string_view", "type_traits", "cstdint", "cstddef",
		} {
			if inc(chdr) {
				flags |= featCppHdr
				break
			}
		}
		return flags
	}
	if strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "pragma") && hasWord(trimmed, "once") {
		flags |= featGNUPragmaOnce
		return flags
	}

	if hasWord(mask, "_Bool") {
		flags |= featStdintStdbool
	}
	if hasWord(mask, "inline") || hasWord(mask, "restrict") || hasWord(mask, "_Complex") {
		flags |= featInlineRestrict
	}
	if hasWord(mask, "_Static_assert") || hasWord(mask, "static_assert") {
		flags |= featStaticAssertKW
	}
	if hasWord(mask, "thread_local") || hasWord(mask, "_Thread_local") || hasWord(mask, "_Atomic") {
		flags |= featC11ThreadsAtomics
	}
	if hasDesignatedInit(mask) {
		flags |= featDesignatedInit
	}
	if hasWord(mask, "constexpr") || hasWord(mask, "nullptr") || hasWord(mask, "_Alignas") || hasWord(mask, "_Generic") || hasWord(mask, "_Alignof") {
		flags |= featC23KW
	}
	if hasWord(mask, "__attribute__") || hasWord(mask, "__extension__") {
		flags |= featGNUAttr
	}
	if strings.Contains(mask, "__builtin_") {
		flags |= featGNUBuiltin
	}
	if hasWord(mask, "typeof") || hasWord(mask, "__typeof__") {
		flags |= featGNUTypeof
	}
	if hasWord(mask, "__asm__") || hasWord(mask, "asm") {
		flags |= featGNUAsm
	}
	for _, kw := range []string{"class", "template", "namespace", "noexcept", "virtual", "typename"} {
		if hasWord(mask, kw) {
			flags |= featCppKW
			break
		}
	}
	if strings.Contains(mask, "::") {
		flags |= featCppScopeOp
	}
	return flags
}

// planMixedDeclarations finds C99 mixed declarations inside `{ ... }` blocks of
// one C source and emits one hoist insertion per block plus one replacement or
// deletion per hoisted declaration, so fix.Build never sees overlapping ranges.
func planMixedDeclarations(full, rel string, lines []scanLine) ([]MigrateEdit, []diag.Diagnostic, []string, map[int]bool) {
	type blockFrame struct {
		insertLine int
		seenStmt   bool
		hoisted    []string
		seenNames  map[string]bool
		featLine   int
	}
	var edits []MigrateEdit
	var diags []diag.Diagnostic
	var skipped []string
	hoistedLines := map[int]bool{}
	var stack []*blockFrame

	flush := func(f *blockFrame) {
		if f == nil || len(f.hoisted) == 0 {
			return
		}
		var b strings.Builder
		for _, decl := range f.hoisted {
			b.WriteString(decl)
			b.WriteString("\n")
		}
		diags = append(diags, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "warning", File: full, Line: f.featLine,
			Message: "Hoist C99 mixed declarations to the top of the enclosing block (strict C89).",
			Fixes: []diag.Fix{{
				ID:            migrateHoistDeclFixID,
				Applicability: diag.ApplicabilityMachine,
				Range:         diag.Range{StartLine: f.insertLine, StartCol: 1, EndLine: f.insertLine, EndCol: 1},
				Replacement:   b.String(),
			}},
		})
	}

	for i, sl := range lines {
		lineNo := i + 1
		code := strings.TrimSpace(sl.mask)
		if code == "" || strings.HasPrefix(code, "#") {
			continue
		}
		// Check for C99 for-loop init declaration (e.g. "for (int i = 0; ...)").
		if len(stack) > 0 && strings.HasPrefix(code, "for") && strings.Contains(code, "(") {
			openIdx := strings.Index(code, "(")
			semiIdx := strings.Index(code[openIdx+1:], ";")
			if semiIdx > 0 {
				initPart := strings.TrimSpace(code[openIdx+1 : openIdx+1+semiIdx])
				if looksLikeDecl(initPart) {
					edits = append(edits, MigrateEdit{
						File: rel, Line: lineNo, Feature: "mixed_declaration",
						Action:  "Hoist the C99 for-loop initializer declaration above the loop for strict C89.",
						Snippet: strings.TrimSpace(sl.raw),
					})
				}
			}
		}

		// Handle brace transitions on this line using literal-masked code.
		opened := strings.Contains(code, "{")
		closed := strings.Contains(code, "}")
		if opened || closed {
			for _, ch := range code {
				switch ch {
				case '{':
					if len(stack) > 0 {
						stack[len(stack)-1].seenStmt = true
					}
					stack = append(stack, &blockFrame{
						insertLine: lineNo + 1,
						seenNames:  map[string]bool{},
						featLine:   lineNo,
					})
				case '}':
					if len(stack) > 0 {
						top := stack[len(stack)-1]
						stack = stack[:len(stack)-1]
						flush(top)
					}
				}
			}
			continue
		}
		if len(stack) == 0 {
			continue
		}
		cur := stack[len(stack)-1]
		d, isDecl := parseLocalDecl(lineNo, sl)
		if !cur.seenStmt {
			if isDecl {
				if d.name != "" {
					cur.seenNames[d.name] = true
				}
				cur.insertLine = lineNo + 1
				continue
			}
			// Non-declaration statement seen inside this block.
			cur.seenStmt = true
			continue
		}
		if !isDecl {
			continue
		}

		// Local declaration appearing after a statement: C99 mixed declaration.
		indent := indentOf(sl.raw)
		if !d.plain {
			edits = append(edits, MigrateEdit{
				File: rel, Line: lineNo, Feature: "mixed_declaration",
				Action:  "Move this declaration to the top of the block by hand: " + d.reason + ".",
				Snippet: d.snippet,
			})
			continue
		}
		if cur.seenNames[d.name] {
			edits = append(edits, MigrateEdit{
				File: rel, Line: lineNo, Feature: "mixed_declaration",
				Action:  fmt.Sprintf("Move shadowed/duplicate declaration of %q to its own scope by hand.", d.name),
				Snippet: d.snippet,
			})
			continue
		}
		cur.seenNames[d.name] = true
		if cur.featLine == 0 || cur.featLine < cur.insertLine {
			cur.featLine = lineNo
		}
		edits = append(edits, MigrateEdit{
			File: rel, Line: lineNo, Feature: "mixed_declaration",
			FixID:       migrateHoistDeclFixID,
			Action:      "Hoist local declaration to the top of the enclosing block.",
			AutoFixable: true, Snippet: d.snippet,
		})
		cur.hoisted = append(cur.hoisted, indent+d.declHead+";")
		hoistedLines[lineNo] = true
		if d.expr == "" {
			diags = append(diags, diag.Diagnostic{
				Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
				Severity: "warning", File: full, Line: lineNo,
				Message: "Hoist uninitialized local declaration.",
				Fixes: []diag.Fix{{
					ID: migrateHoistDeclFixID, Applicability: diag.ApplicabilityMachine,
					Range:       diag.Range{StartLine: lineNo, StartCol: 1, EndLine: lineNo + 1, EndCol: 1},
					Replacement: "",
				}},
			})
		} else {
			repl := indent + d.name + " = " + d.expr + ";\n"
			if sl.hasLC {
				repl = indent + d.name + " = " + d.expr + "; /*" + sanitizeLineComment(sl.comment) + " */\n"
			}
			diags = append(diags, diag.Diagnostic{
				Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
				Severity: "warning", File: full, Line: lineNo,
				Message: "Hoist initializer out of the declaration (assign after the hoisted declaration).",
				Fixes: []diag.Fix{{
					ID: migrateHoistDeclFixID, Applicability: diag.ApplicabilityMachine,
					Range:       diag.Range{StartLine: lineNo, StartCol: 1, EndLine: lineNo + 1, EndCol: 1},
					Replacement: repl,
				}},
			})
		}
	}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		flush(top)
	}
	return edits, diags, skipped, hoistedLines
}

// ApplyMigrateEdits writes the machine-applicable edits of plan to disk.
func ApplyMigrateEdits(dir string, plan fix.Plan) error {
	if len(plan.Edits) == 0 {
		return nil
	}
	return plan.Apply(dir)
}

// PromoteSliceMetadata promotes the slice to toTier: line-1 stamps, the
// manifest's compliance and a mechanically re-pinned lock. It returns a
// rollback closure that restores every snapshotted file.
// SnapshotSliceFiles saves the current bytes of a slice's manifest, lock,
// state, headers, sources, and tests and returns a rollback closure that
// restores them (and removes any files created after the snapshot).
func SnapshotSliceFiles(dir string, m *contract.Manifest) (func(), error) {
	noop := func() {}
	if m == nil {
		return noop, fmt.Errorf("snapshot: no manifest")
	}
	files := []string{contract.ManifestFilename, contract.LockFilename, contract.StateFilename}
	files = append(files, m.Header)
	files = append(files, m.AllSources()...)
	files = append(files, m.GeneratedHeaders()...)
	files = append(files, m.Tests...)

	seen := map[string]bool{}
	orig := map[string][]byte{}
	mode := map[string]os.FileMode{}
	existed := map[string]bool{}
	var tracked []string
	for _, rel := range files {
		if strings.TrimSpace(rel) == "" {
			continue
		}
		p := filepath.Clean(rel)
		if seen[p] {
			continue
		}
		seen[p] = true
		tracked = append(tracked, p)
		full := filepath.Join(dir, p)
		info, err := os.Stat(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return noop, err
		}
		b, err := os.ReadFile(full)
		if err != nil {
			return noop, err
		}
		orig[p], mode[p], existed[p] = b, info.Mode().Perm(), true
	}
	return func() {
		for _, p := range tracked {
			full := filepath.Join(dir, p)
			if existed[p] {
				_ = os.WriteFile(full, orig[p], mode[p])
			} else {
				_ = os.Remove(full)
			}
		}
	}, nil
}

// PromoteSliceMetadata updates provenance stamps, manifest compliance, and
// lockfile for a promoted tier, returning a rollback closure on failure.
func PromoteSliceMetadata(dir string, m *contract.Manifest, toTier, ver string) (func(), error) {
	noop := func() {}
	if m == nil {
		return noop, fmt.Errorf("promote: no manifest")
	}
	if !contract.ValidCompliance(toTier) {
		return noop, fmt.Errorf("promote: %q is not one of the sixteen compliance tiers", toTier)
	}
	rollback, err := SnapshotSliceFiles(dir, m)
	if err != nil {
		return noop, err
	}
	stamped := []string{m.Header}
	stamped = append(stamped, m.AllSources()...)
	stamped = append(stamped, m.GeneratedHeaders()...)
	stamped = append(stamped, m.Tests...)

	reason := ""
	if toTier != contract.CompliancePortable {
		if toTier == m.EffectiveCompliance() && len(strings.TrimSpace(m.ComplianceReason)) >= 10 {
			reason = strings.TrimSpace(m.ComplianceReason)
		} else {
			reason = fmt.Sprintf("mechanical promotion to compliance tier %s by tartarus migrate", toTier)
		}
	}
	stamp := fix.StampFor(ver, 2, m.Env, m.Memory, toTier, reason)
	seenStamp := map[string]bool{}
	for _, rel := range stamped {
		if strings.TrimSpace(rel) == "" || isAsmPath(rel) {
			continue
		}
		p := filepath.Clean(rel)
		if seenStamp[p] {
			continue
		}
		seenStamp[p] = true
		full := filepath.Join(dir, p)
		info, serr := os.Stat(full)
		if serr != nil {
			rollback()
			return noop, serr
		}
		b, err := os.ReadFile(full)
		if err != nil {
			rollback()
			return noop, err
		}
		content := string(b)
		var next string
		if strings.HasPrefix(content, fix.StampPrefix) {
			_, rest, hasNL := strings.Cut(content, "\n")
			if hasNL {
				next = stamp + "\n" + rest
			} else {
				next = stamp + "\n"
			}
		} else {
			next = stamp + "\n" + content
		}
		if err := os.WriteFile(full, []byte(next), info.Mode().Perm()); err != nil {
			rollback()
			return noop, err
		}
	}

	manifestPath := filepath.Join(dir, contract.ManifestFilename)
	origManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		rollback()
		return noop, err
	}
	var raw map[string]any
	if err := json.Unmarshal(origManifest, &raw); err != nil {
		rollback()
		return noop, fmt.Errorf("parse %s: %w", contract.ManifestFilename, err)
	}
	raw["schema_version"] = 2
	raw["compliance"] = toTier
	if toTier == contract.CompliancePortable {
		delete(raw, "compliance_reason")
	} else {
		raw["compliance_reason"] = reason
	}
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		rollback()
		return noop, err
	}
	minfo, _ := os.Stat(manifestPath)
	mperm := os.FileMode(0o644)
	if minfo != nil {
		mperm = minfo.Mode().Perm()
	}
	if err := os.WriteFile(manifestPath, append(out, '\n'), mperm); err != nil {
		rollback()
		return noop, err
	}
	nm, err := contract.LoadManifest(dir)
	if err != nil {
		rollback()
		return noop, fmt.Errorf("promoted manifest invalid: %w", err)
	}

	old, lerr := contract.LoadLock(dir)
	if lerr != nil && !os.IsNotExist(lerr) {
		rollback()
		return noop, fmt.Errorf("read lock: %w", lerr)
	}
	if old == nil {
		return rollback, nil
	}
	lf, err := contract.ComputeLockWithOracle(dir, nm, old.OracleDiffLines)
	if err != nil {
		rollback()
		return noop, err
	}
	lf.CarryAmendments(old)
	if err := contract.WriteLock(dir, lf); err != nil {
		rollback()
		return noop, err
	}
	if st, serr := contract.LoadState(dir); serr == nil && st != nil {
		amendReason := fmt.Sprintf("tartarus migrate --to %s (mechanical promotion)", toTier)
		st.Amendments = append(st.Amendments, contract.Amendment{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Reason:    amendReason, PrevDigest: old.LockDigest, NewDigest: lf.LockDigest, Mechanical: true,
		})
		if serr := contract.SaveState(dir, st); serr != nil {
			rollback()
			return noop, serr
		}
	}
	return rollback, nil
}

// resolvedIncludeDir finds the directory holding tartarus.h for extraction.
func resolvedIncludeDir(dir string) string {
	if p := filepath.Join(includeDir(), "tartarus.h"); fileExists(p) {
		return includeDir()
	}
	roots := []string{}
	if dir != "" {
		roots = append(roots, dir)
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		roots = append(roots, wd)
	}
	for _, start := range roots {
		cur, err := filepath.Abs(start)
		if err != nil {
			continue
		}
		for i := 0; i < 8; i++ {
			if p := filepath.Join(cur, "include", "tartarus.h"); fileExists(p) {
				return filepath.Join(cur, "include")
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	return includeDir()
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// funcCandidate is one top-level or namespace-level function definition.
type funcCandidate struct {
	name        string
	signature   string
	file        string
	start       int
	end         int
	text        string
	inNamespace bool
}

// findFunctions extracts function definitions from one source text, keeping a
// leading `template <...>` header attached so templates are rejected by C89.
func findFunctions(rel, text string) []funcCandidate {
	lines := strings.Split(text, "\n")
	var out []funcCandidate
	nsDepth := 0
	i := 0
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "namespace ") {
			if strings.Contains(line, "{") {
				nsDepth++
			}
			i++
			continue
		}
		if strings.HasPrefix(line, "}") {
			if nsDepth > 0 {
				nsDepth--
			}
			i++
			continue
		}
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") ||
			strings.HasPrefix(line, "*") || strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, "using ") {
			i++
			continue
		}
		if strings.HasPrefix(line, "class ") || strings.HasPrefix(line, "struct ") {
			if strings.Contains(line, "{") || (i+1 < len(lines) && strings.Contains(lines[i+1], "{")) {
				body := 0
				for i < len(lines) {
					body += strings.Count(lines[i], "{") - strings.Count(lines[i], "}")
					if body <= 0 && strings.Contains(lines[i], "}") {
						break
					}
					i++
				}
				i++
				continue
			}
		}
		start := i
		header := make([]string, 0, 2)
		for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "template") {
			header = append(header, lines[i])
			i++
		}
		if i >= len(lines) {
			break
		}
		// Accumulate a signature until we see '{' or ';'.
		sigStart := i
		var sig strings.Builder
		depth := 0
		for i < len(lines) {
			l := lines[i]
			sig.WriteString(l)
			sig.WriteString("\n")
			depth += strings.Count(l, "{") - strings.Count(l, "}")
			if strings.Contains(l, "{") || strings.Contains(l, ";") {
				break
			}
			i++
		}
		if i >= len(lines) || !strings.Contains(lines[i], "{") {
			i = sigStart + 1
			continue
		}
		name := funcNameFromSig(sig.String())
		if name == "" || name == "main" {
			i = sigStart + 1
			continue
		}
		body := 0
		for i < len(lines) {
			body += strings.Count(lines[i], "{") - strings.Count(lines[i], "}")
			if body <= 0 && strings.Contains(lines[i], "}") {
				break
			}
			i++
		}
		if i >= len(lines) {
			break
		}
		end := i
		var full strings.Builder
		for _, h := range header {
			full.WriteString(h)
			full.WriteString("\n")
		}
		for j := sigStart; j <= end; j++ {
			full.WriteString(lines[j])
			full.WriteString("\n")
		}
		out = append(out, funcCandidate{
			name:        name,
			signature:   strings.TrimSpace(strings.SplitN(sig.String(), "{", 2)[0]),
			file:        rel,
			start:       start + 1,
			end:         end + 1,
			text:        full.String(),
			inNamespace: nsDepth > 0,
		})
		i = end + 1
	}
	return out
}

func funcNameFromSig(sig string) string {
	open := strings.Index(sig, "(")
	if open <= 0 {
		return ""
	}
	head := strings.TrimSpace(sig[:open])
	if head == "" || strings.ContainsAny(head, "();=,") {
		return ""
	}
	fields := strings.Fields(head)
	if len(fields) == 0 {
		return ""
	}
	name := fields[len(fields)-1]
	name = strings.TrimPrefix(name, "*")
	if name == "" || name == "if" || name == "for" || name == "while" || name == "switch" || name == "return" {
		return ""
	}
	for _, r := range name {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return ""
		}
	}
	return name
}

// RunMigrateExtract proposes C++/GNU function bodies that already compile as
// strict C89 in a portable sibling slice. It never edits a file.
func RunMigrateExtract(ctx context.Context, dir string, m *contract.Manifest, opts MigrateOptions) MigrateReport {
	rep := MigrateReport{
		ReportSchema:         diag.ReportSchemaVersion,
		Status:               diag.StatusPass,
		Phase:                MigratePhase,
		ToTier:               opts.ToTier,
		DryRun:               true,
		Extract:              true,
		Edits:                []MigrateEdit{},
		ExtractableFunctions: []ExtractableFunction{},
		Diagnostics:          []diag.Diagnostic{},
	}
	if m == nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", Message: "migrate --extract needs a loaded manifest",
		})
		return rep
	}
	rep.Slice = m.Name
	rep.FromTier = m.EffectiveCompliance()
	if opts.ToTier != contract.CompliancePortable || !contract.IsCxxTier(m.EffectiveCompliance()) {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", File: contract.ManifestFilename,
			Message: fmt.Sprintf("migrate --extract needs --to %s on a C++/GNU++ slice (slice is %q)",
				contract.CompliancePortable, m.EffectiveCompliance()),
		})
		return rep
	}

	driver := driverForCompliance("gcc", contract.CompliancePortable)
	inc := resolvedIncludeDir(dir)
	incArgs := []string{"-I" + inc, "-I" + dir}
	totalLines := 0
	extractedLines := 0

	tmpRoot, terr := os.MkdirTemp("", "tartarus-migrate-extract-*")
	if terr != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: MigrateManifestGate, Tool: "tartarus", RuleID: MigrateEditRuleID,
			Severity: "error", Message: fmt.Sprintf("create temp dir for C89 trial compile: %v", terr),
		})
		return rep
	}
	defer os.RemoveAll(tmpRoot)

	files := append([]string{m.Header}, m.AllSources()...)
	seen := map[string]bool{}
	for _, rel := range files {
		if strings.TrimSpace(rel) == "" || isAsmPath(rel) || seen[filepath.Clean(rel)] {
			continue
		}
		seen[filepath.Clean(rel)] = true
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if !isCxxOrHeaderPath(rel) {
			continue
		}
		text := string(b)
		totalLines += len(strings.Split(strings.TrimSuffix(text, "\n"), "\n"))
		for _, c := range findFunctions(rel, text) {
			if c.inNamespace {
				rep.NonExtractableCount++
				continue
			}
			if c89Compiles(ctx, tmpRoot, driver, incArgs, c) {
				rep.ExtractableFunctions = append(rep.ExtractableFunctions, ExtractableFunction{
					Name:      c.name,
					Signature: c.signature,
					File:      c.file,
					Line:      c.start,
					EndLine:   c.end,
					Lines:     c.end - c.start + 1,
					Compiler:  driver,
				})
				extractedLines += c.end - c.start + 1
			} else {
				rep.NonExtractableCount++
			}
		}
	}

	// The C++ slice itself stays at its current tier (portable_ratio = 0);
	// portable_ratio_delta reports the prospective Tier 0 line fraction gained
	// by extracting the pure candidates into the proposed portable sibling slice.
	rep.PortableRatioBefore = 0
	rep.PortableRatio = 0
	if totalLines > 0 {
		rep.PortableRatioDelta = float64(extractedLines) / float64(totalLines)
	}

	rTo, ok1 := contract.TierRank(contract.CompliancePortable)
	rFrom, ok2 := contract.TierRank(m.EffectiveCompliance())
	legalUnderU9 := ok1 && ok2 && rTo <= rFrom

	core := m.Name + "_core"
	rep.ExtractBlueprint = &ExtractBlueprint{
		SiblingSlice:    core,
		SiblingTier:     contract.CompliancePortable,
		SiblingHeader:   core + ".h",
		SiblingHpp:      core + ".hpp",
		SiblingSource:   core + ".c",
		SiblingManifest: core + "/" + contract.ManifestFilename,
		ReparentSlice:   m.Name,
		ReparentTier:    m.EffectiveCompliance(),
		AddedDep:        "../" + core,
		LegalUnderU9:    legalUnderU9,
		TierRegression:  false,
		Steps: []string{
			fmt.Sprintf("Create sibling slice %q at %s with compliance %s (C89 core, generated %s for C++ consumers).",
				core, core+"/", contract.CompliancePortable, core+".hpp"),
			fmt.Sprintf("Move the %d extractable function(s) verbatim into %s.c and declare them in %s.h.",
				len(rep.ExtractableFunctions), core, core),
			fmt.Sprintf("Add deps: [\"../%s\"] to %s/%s (legal under U9: a portable slice is always a legal dependency).",
				core, m.Name, contract.ManifestFilename),
			"Re-lock both slices and re-run tartarus check on each; the parent slice keeps its tier (no regression).",
		},
	}
	return rep
}

// c89Compiles reports whether one function body compiles as strict C89.
func c89Compiles(ctx context.Context, tmpRoot, driver string, incArgs []string, c funcCandidate) bool {
	if tmpRoot == "" {
		return false
	}
	f, err := os.CreateTemp(tmpRoot, "cand-*.c")
	if err != nil {
		return false
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.WriteString("#include \"tartarus.h\"\n" + c.text); err != nil {
		f.Close()
		return false
	}
	if err := f.Close(); err != nil {
		return false
	}
	args := append([]string{}, stdArgsForDialect("c89")...)
	args = append(args, "-fsyntax-only", "-Wall", "-Wextra", "-Werror")
	args = append(args, incArgs...)
	args = append(args, name)
	res := runCmd(ctx, CompileTimeout, nil, tmpRoot, driver, args...)
	return res.ExitCode == 0
}

// FormatMigrateHuman renders a concise human summary of a migrate report.
func FormatMigrateHuman(rep MigrateReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tartarus [migrate] status=%s slice=%s %s -> %s (dry_run=%t applied=%t promoted=%t)\n",
		strings.ToUpper(rep.Status), rep.Slice, rep.FromTier, rep.ToTier,
		rep.DryRun, rep.Applied, rep.Promoted)
	fmt.Fprintf(&b, "  edits=%d blockers=%d portable_ratio=%.3f (before %.3f, delta %+.3f)\n",
		len(rep.Edits), rep.Blockers, rep.PortableRatio, rep.PortableRatioBefore, rep.PortableRatioDelta)
	if rep.TierRatchetBest != "" {
		fmt.Fprintf(&b, "  tier_ratchet=%s best=%s\n", rep.TierRatchetFile, rep.TierRatchetBest)
	}
	for _, e := range rep.Edits {
		loc := fmt.Sprintf("%s:%d", e.File, e.Line)
		mark := "manual"
		if e.AutoFixable {
			mark = "auto"
		}
		fmt.Fprintf(&b, "  %-24s %-18s [%s] %s\n", loc, e.Feature, mark, e.Action)
	}
	if len(rep.ExtractableFunctions) > 0 {
		fmt.Fprintf(&b, "  extractable_functions=%d non_extractable=%d\n",
			len(rep.ExtractableFunctions), rep.NonExtractableCount)
		for _, f := range rep.ExtractableFunctions {
			fmt.Fprintf(&b, "    %s:%d-%d %s\n", f.File, f.Line, f.EndLine, f.Name)
		}
	}
	if bp := rep.ExtractBlueprint; bp != nil {
		fmt.Fprintf(&b, "  blueprint: %s (%s) + %s -> deps [\"../%s\"] legal_under_u9=%t tier_regression=%t\n",
			bp.SiblingSlice, bp.SiblingTier, bp.SiblingHpp, bp.SiblingSlice, bp.LegalUnderU9, bp.TierRegression)
	}
	if rep.Diff != "" {
		fmt.Fprintf(&b, "  diff:\n%s", rep.Diff)
	}
	for _, d := range rep.Diagnostics {
		fmt.Fprintf(&b, "  %s: %s %s:%d %s\n", strings.ToUpper(d.Severity), d.RuleID, d.File, d.Line, d.Message)
	}
	return b.String()
}
