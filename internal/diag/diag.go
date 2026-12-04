package diag

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	StatusPass             = "pass"
	StatusFail             = "fail"
	StatusSkipped          = "skipped"
	StatusAbortAndEscalate = "abort_and_escalate"

	PhaseContract = "contract"
	PhaseVerify   = "verify"
	PhaseDoctor   = "doctor"
	PhaseTriage   = "triage"
	PhaseRatchet  = "ratchet"
)

// ReportSchemaVersion is the wire schema version stamped into every Report
// (report_schema) and described by schemas/report.v2.json.
const ReportSchemaVersion = 2

// Fix applicability values (Diagnostic.Fixes[].applicability).
const (
	ApplicabilityMachine   = "machine"
	ApplicabilitySuggested = "suggested"
	ApplicabilityNone      = "none"
)

// RatchetSummary describes shrink-only brownfield L1 baseline evaluation results.
type RatchetSummary struct {
	BaselineBefore int  `json:"baseline_before"`
	BaselineAfter  int  `json:"baseline_after"`
	ShrunkBy       int  `json:"shrunk_by"`
	Suppressed     int  `json:"suppressed,omitempty"`
	DebtCleared    bool `json:"debt_cleared"`
}

// Diagnostic represents a single normalized Tartarus finding across any gate.
type Diagnostic struct {
	Gate        string      `json:"gate"`
	Tool        string      `json:"tool"`
	RuleID      string      `json:"rule_id"`
	Severity    string      `json:"severity"`
	File        string      `json:"file,omitempty"`
	Line        int         `json:"line,omitempty"`
	Column      int         `json:"column,omitempty"`
	Message     string      `json:"message"`
	Hint        string      `json:"hint,omitempty"`
	Fingerprint string      `json:"fingerprint"`
	Related     []Location  `json:"related,omitempty"`
	Fixes       []Fix       `json:"fixes,omitempty"`
	FaultClass  string      `json:"fault_class,omitempty"`
	Provenance  *Provenance `json:"provenance,omitempty"`
}

// Location is a secondary place a diagnostic points at. Only Message is
// required, so a finding can reference an address or instruction text that has
// no file position.
type Location struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

// Range is the 1-based source range a Fix rewrites.
type Range struct {
	StartLine int `json:"start_line"`
	StartCol  int `json:"start_col"`
	EndLine   int `json:"end_line"`
	EndCol    int `json:"end_col"`
}

// Fix is a repair proposal for a diagnostic. Applicability is one of
// ApplicabilityMachine, ApplicabilitySuggested or ApplicabilityNone;
// NoMechanicalFixReason explains ApplicabilityNone.
type Fix struct {
	ID                    string `json:"id"`
	Range                 Range  `json:"range"`
	Replacement           string `json:"replacement"`
	Applicability         string `json:"applicability"`
	NoMechanicalFixReason string `json:"no_mechanical_fix_reason,omitempty"`
}

// Provenance is reserved: CP 3.6 (D18) fills in full typed provenance for every
// gate result (including whether a toolchain was user_supplied or substitute).
// It is an empty placeholder today and therefore always marshals as {}.
type Provenance struct{}

// GateResult captures the outcome and timing of one mechanical verification gate.
type GateResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Summary    string `json:"summary,omitempty"`
}

// Report is the unified machine- and human-readable output emitted by tartarus.
type Report struct {
	ReportSchema    int             `json:"report_schema"`
	Status          string          `json:"status"`
	Phase           string          `json:"phase"`
	Slice           string          `json:"slice,omitempty"`
	Attempt         int             `json:"attempt,omitempty"`
	MaxRetries      int             `json:"max_retries,omitempty"`
	Amendments      int             `json:"amendments,omitempty"`
	MaxAmendments   int             `json:"max_amendments,omitempty"`
	OracleDiffLines []string        `json:"oracle_diff_lines,omitempty"`
	Ratchet         *RatchetSummary `json:"ratchet,omitempty"`
	Gates           []GateResult    `json:"gates"`
	Diagnostics     []Diagnostic    `json:"diagnostics"`
}

// EnrichHints populates any empty diagnostic Hint from the centralized rule registry
// so every emitted L0-L5 diagnostic is self-teaching.
func (r *Report) EnrichHints() {
	for i := range r.Diagnostics {
		if strings.TrimSpace(r.Diagnostics[i].Hint) != "" {
			continue
		}
		if doc, ok := LookupRule(r.Diagnostics[i].RuleID); ok && strings.TrimSpace(doc.Hint) != "" {
			r.Diagnostics[i].Hint = doc.Hint
			continue
		}
		if r.Diagnostics[i].RuleID != "" {
			r.Diagnostics[i].Hint = fmt.Sprintf("Run 'tartarus explain %s' or 'tartarus guide' for remediation guidance.", r.Diagnostics[i].RuleID)
		} else {
			r.Diagnostics[i].Hint = "Run 'tartarus guide' for C89 verification rules and remediation guidance."
		}
	}
}

var (
	fingerprintQuotedRe = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	fingerprintDigitsRe = regexp.MustCompile(`[0-9]+`)
)

// fingerprintPath normalizes a slice-relative path: slash separators and no
// leading "./".
func fingerprintPath(file string) string {
	p := filepath.ToSlash(strings.TrimSpace(file))
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return p
}

// fingerprintMessage strips the volatile parts of a message: quoted paths and
// digit runs, so fixes that only move or renumber code keep the fingerprint.
func fingerprintMessage(msg string) string {
	msg = fingerprintQuotedRe.ReplaceAllStringFunc(msg, func(quoted string) string {
		if strings.ContainsRune(quoted, '/') {
			return "<path>"
		}
		return quoted
	})
	return fingerprintDigitsRe.ReplaceAllString(msg, "#")
}

// computeFingerprint returns the first 16 hex characters of SHA-256 over
// rule_id|gate|file|normalized message. Line and column are deliberately
// excluded: the fingerprint must survive edits that only move code.
func computeFingerprint(d Diagnostic) string {
	key := strings.Join([]string{
		d.RuleID,
		d.Gate,
		fingerprintPath(d.File),
		fingerprintMessage(d.Message),
	}, "|")
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:16]
}

// Stamp makes a report schema-2 complete without reordering it: it sets
// report_schema, turns nil gate/diagnostic lists into empty ones, and
// fingerprints every diagnostic. Every --json emit path calls it.
func (r *Report) Stamp() {
	// Always the current version: a report decoded from an older runner may
	// carry 0 or a stale value, but its diagnostics are re-fingerprinted here.
	r.ReportSchema = ReportSchemaVersion
	// Empty lists marshal as [] (not null): the schema requires arrays.
	if r.Gates == nil {
		r.Gates = []GateResult{}
	}
	if r.Diagnostics == nil {
		r.Diagnostics = []Diagnostic{}
	}
	FingerprintAll(r.Diagnostics)
}

// FingerprintAll sets Fingerprint on every diagnostic, for payloads that carry
// diagnostics outside a Report (the image report).
func FingerprintAll(ds []Diagnostic) {
	for i := range ds {
		ds[i].Fingerprint = computeFingerprint(ds[i])
	}
}

// SortAndDedupe ensures deterministic ordering, enriches hints, stamps the
// schema version and fingerprints, and removes identical findings.
func (r *Report) SortAndDedupe() {
	r.EnrichHints()
	r.Stamp()
	sort.Slice(r.Gates, func(i, j int) bool {
		return r.Gates[i].Name < r.Gates[j].Name
	})

	sort.Slice(r.Diagnostics, func(i, j int) bool {
		a, b := r.Diagnostics[i], r.Diagnostics[j]
		if a.Gate != b.Gate {
			return a.Gate < b.Gate
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		return a.Message < b.Message
	})

	seen := make(map[string]struct{}, len(r.Diagnostics))
	out := make([]Diagnostic, 0, len(r.Diagnostics))
	for _, d := range r.Diagnostics {
		key := fmt.Sprintf("%s|%s|%d|%d|%s|%s", d.Gate, d.File, d.Line, d.Column, d.RuleID, d.Message)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, d)
	}
	r.Diagnostics = out
}

// FormatHuman renders a concise terminal summary of the verification report.
func (r *Report) FormatHuman() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tartarus [%s] status=%s", r.Phase, strings.ToUpper(r.Status))
	if r.Slice != "" {
		fmt.Fprintf(&b, " slice=%s", r.Slice)
	}
	if r.MaxRetries > 0 {
		fmt.Fprintf(&b, " attempt=%d/%d amendments=%d/%d", r.Attempt, r.MaxRetries, r.Amendments, r.MaxAmendments)
	}
	b.WriteByte('\n')
	if r.Ratchet != nil {
		fmt.Fprintf(&b, "  Ratchet: debt %d -> %d (shrunk_by=%d, suppressed=%d, cleared=%v)\n",
			r.Ratchet.BaselineBefore, r.Ratchet.BaselineAfter,
			r.Ratchet.ShrunkBy, r.Ratchet.Suppressed, r.Ratchet.DebtCleared)
	}

	for _, g := range r.Gates {
		fmt.Fprintf(&b, "  - %-20s %-7s (%dms)", g.Name, g.Status, g.DurationMs)
		if g.Summary != "" {
			fmt.Fprintf(&b, "  %s", g.Summary)
		}
		b.WriteByte('\n')
	}

	if len(r.Diagnostics) > 0 {
		b.WriteString("\nDiagnostics:\n")
		for _, d := range r.Diagnostics {
			loc := d.File
			if loc != "" && d.Line > 0 {
				loc = fmt.Sprintf("%s:%d", d.File, d.Line)
				if d.Column > 0 {
					loc = fmt.Sprintf("%s:%d", loc, d.Column)
				}
			}
			if loc != "" {
				fmt.Fprintf(&b, "  [%s] %s (%s) %s: %s\n", d.Gate, d.RuleID, d.Severity, loc, d.Message)
			} else {
				fmt.Fprintf(&b, "  [%s] %s (%s): %s\n", d.Gate, d.RuleID, d.Severity, d.Message)
			}
			if d.Hint != "" {
				fmt.Fprintf(&b, "      hint: %s\n", d.Hint)
			}
		}
	}
	return b.String()
}

var compilerDiagRe = regexp.MustCompile(`^(.+?):(\d+):(?:(\d+):)?\s*(fatal error|error|warning):\s*(.+)$`)
var tidyCheckRe = regexp.MustCompile(`\[([a-zA-Z0-9_.,-]+)\]\s*$`)

// CleanSlicePath strips container prefixes so paths remain slice-relative.
func CleanSlicePath(raw string) string {
	p := strings.TrimSpace(raw)
	p = strings.TrimPrefix(p, "/workspace/src/")
	p = strings.TrimPrefix(p, "./")
	return p
}

// ParseCompilerDiagnostics parses GCC, Clang, or Clang-Tidy stderr/stdout output.
func ParseCompilerDiagnostics(gate, tool, output string) []Diagnostic {
	var diags []Diagnostic
	lines := strings.Split(output, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		m := compilerDiagRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		sev := m[4]
		if sev == "fatal error" {
			sev = "error"
		}
		ln, _ := strconv.Atoi(m[2])
		col := 0
		if m[3] != "" {
			col, _ = strconv.Atoi(m[3])
		}
		msg := strings.TrimSpace(m[5])
		ruleID := fmt.Sprintf("T-%s", strings.ToUpper(tool))
		if cm := tidyCheckRe.FindStringSubmatch(msg); cm != nil {
			tag := strings.TrimSpace(cm[1])
			tag = strings.TrimSuffix(tag, ",-warnings-as-errors")
			if tag != "" {
				ruleID = fmt.Sprintf("T-%s-%s", strings.ToUpper(tool), tag)
			}
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     tool,
			RuleID:   ruleID,
			Severity: sev,
			File:     CleanSlicePath(m[1]),
			Line:     ln,
			Column:   col,
			Message:  msg,
		})
	}
	return diags
}

// ParseTartarusLintJSON parses the JSON array emitted by tartarus-lint.
func ParseTartarusLintJSON(gate, output string) ([]Diagnostic, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil
	}
	type lintItem struct {
		RuleID   string `json:"rule_id"`
		Severity string `json:"severity"`
		File     string `json:"file"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
		Message  string `json:"message"`
		Hint     string `json:"hint"`
	}
	var items []lintItem
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse tartarus-lint json: %w", err)
	}
	diags := make([]Diagnostic, 0, len(items))
	for _, it := range items {
		sev := it.Severity
		if sev == "" {
			sev = "error"
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     "tartarus-lint",
			RuleID:   it.RuleID,
			Severity: sev,
			File:     CleanSlicePath(it.File),
			Line:     it.Line,
			Column:   it.Column,
			Message:  it.Message,
			Hint:     it.Hint,
		})
	}
	return diags, nil
}

type cppcheckResults struct {
	XMLName xml.Name        `xml:"results"`
	Errors  []cppcheckError `xml:"errors>error"`
}

type cppcheckError struct {
	ID        string             `xml:"id,attr"`
	Severity  string             `xml:"severity,attr"`
	Msg       string             `xml:"msg,attr"`
	Verbose   string             `xml:"verbose,attr"`
	Locations []cppcheckLocation `xml:"location"`
}

type cppcheckLocation struct {
	File   string `xml:"file,attr"`
	Line   int    `xml:"line,attr"`
	Column int    `xml:"column,attr"`
}

// ParseCppcheckXML parses Cppcheck XML v2 output and maps MISRA IDs to original Tartarus IDs.
func ParseCppcheckXML(gate, xmlData string) ([]Diagnostic, error) {
	return ParseCppcheckXMLInDir(gate, "", xmlData)
}

func isTautologicalAssertArg(arg string) bool {
	s := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, arg)
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	switch s {
	case "", "1", "0", "1U", "0U", "T_TRUE", "T_FALSE":
		return true
	default:
		return false
	}
}

func isBenignTAssertPrecondition(e cppcheckError, sliceDir, relFile string, line int, fileLines map[string][]string) bool {
	switch e.ID {
	case "knownConditionTrueFalse", "nullPointerRedundantCheck", "misra-c2012-14.3":
	default:
		return false
	}
	combinedMsg := strings.ToLower(e.Msg + " " + e.Verbose)
	if strings.Contains(combinedMsg, "dereference") {
		return false
	}
	if sliceDir == "" || relFile == "" || line <= 0 {
		return false
	}
	lines, ok := fileLines[relFile]
	if !ok {
		data, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(relFile)))
		if err != nil {
			fileLines[relFile] = nil
			return false
		}
		lines = strings.Split(string(data), "\n")
		fileLines[relFile] = lines
	}
	if len(lines) == 0 || line > len(lines) {
		return false
	}
	checkIdx := line - 1
	stmt := strings.TrimSpace(lines[checkIdx])
	if !strings.HasPrefix(stmt, "T_ASSERT(") && checkIdx > 0 {
		prev := strings.TrimSpace(lines[checkIdx-1])
		if strings.HasPrefix(prev, "T_ASSERT(") && !strings.HasSuffix(prev, ";") {
			stmt = prev + " " + stmt
		}
	}
	if !strings.HasPrefix(stmt, "T_ASSERT(") {
		return false
	}
	inner := strings.TrimPrefix(stmt, "T_ASSERT(")
	if endIdx := strings.LastIndex(inner, ");"); endIdx >= 0 {
		inner = inner[:endIdx]
	} else if endIdx := strings.LastIndex(inner, ")"); endIdx >= 0 {
		inner = inner[:endIdx]
	}
	return !isTautologicalAssertArg(inner)
}

// ParseCppcheckXMLInDir parses Cppcheck XML v2 output with slice-local T_ASSERT precondition context.
func ParseCppcheckXMLInDir(gate, sliceDir, xmlData string) ([]Diagnostic, error) {
	start := strings.Index(xmlData, "<results")
	if start < 0 {
		return nil, nil
	}
	var parsed cppcheckResults
	if err := xml.Unmarshal([]byte(xmlData[start:]), &parsed); err != nil {
		return nil, fmt.Errorf("parse cppcheck xml: %w", err)
	}

	fileLines := make(map[string][]string)
	var diags []Diagnostic
	for _, e := range parsed.Errors {
		// Suppress informational setup/system-include notices and intentionally overridden rules.
		if e.ID == "missingIncludeSystem" || e.ID == "misra-config" ||
			e.ID == "unmatchedSuppression" || e.ID == "toomanyconfigs" ||
			e.ID == "checkersReport" || e.ID == "normalCheckLevelMaxBranches" {
			continue
		}
		if IsSuppressedMisraID(e.ID) {
			continue
		}

		// Ignore findings originating outside the slice headers/sources (e.g., runtime shim).
		file := ""
		line := 0
		col := 0
		if len(e.Locations) > 0 {
			rawFile := e.Locations[0].File
			if strings.HasPrefix(rawFile, "/opt/tartarus/include/") || strings.HasPrefix(rawFile, "/deps/") {
				continue
			}
			file = CleanSlicePath(rawFile)
			line = e.Locations[0].Line
			col = e.Locations[0].Column
		}

		if isBenignTAssertPrecondition(e, sliceDir, file, line, fileLines) {
			continue
		}

		ruleID, msg, hint := TranslateCppcheckID(e.ID, e.Msg)
		sev := "error"
		if e.Severity == "information" {
			continue
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     "cppcheck",
			RuleID:   ruleID,
			Severity: sev,
			File:     file,
			Line:     line,
			Column:   col,
			Message:  msg,
			Hint:     hint,
		})
	}
	return diags, nil
}
