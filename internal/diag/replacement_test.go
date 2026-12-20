package diag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

type replacementGapsFile struct {
	SchemaVersion int              `json:"schema_version"`
	Policy        string           `json:"policy"`
	Gaps          []replacementGap `json:"gaps"`
}

type replacementGap struct {
	Banned       string `json:"banned"`
	Reason       string `json:"reason"`
	Owner        string `json:"owner"`
	PlannedSlice string `json:"planned_slice"`
}

// initialReplacementGaps is the immutable CP 7.27 ceiling for
// replacement_gaps.json: rows may only be removed, never added.
var initialReplacementGaps = map[string]bool{
	"atof":    true,
	"longjmp": true,
	"popen":   true,
	"setjmp":  true,
	"system":  true,
}

type sliceManifestInfo struct {
	Name            string   `json:"name"`
	Header          string   `json:"header"`
	Compliance      string   `json:"compliance"`
	Tests           []string `json:"tests"`
	FormalHarness   string   `json:"formal_harness"`
	FormalHarnesses []string `json:"formal_harnesses"`
	Deps            []string `json:"deps"`
	Spill           *struct {
		Deps []string `json:"deps"`
	} `json:"spill"`
}

func loadReplacementGaps(path string) (replacementGapsFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return replacementGapsFile{}, err
	}
	var gf replacementGapsFile
	if err := json.Unmarshal(b, &gf); err != nil {
		return replacementGapsFile{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return gf, nil
}

// extractBalancedBlock returns the substring inside the outermost '{' ... '}'
// starting at or after offset start.
func extractBalancedBlock(src string, start int) (string, error) {
	open := strings.IndexByte(src[start:], '{')
	if open < 0 {
		return "", fmt.Errorf("missing opening brace")
	}
	i := start + open
	depth := 0
	inStr := false
	inChar := false
	inLine := false
	inBlock := false
	for j := i; j < len(src); j++ {
		c := src[j]
		if inLine {
			if c == '\n' {
				inLine = false
			}
			continue
		}
		if inBlock {
			if c == '*' && j+1 < len(src) && src[j+1] == '/' {
				inBlock = false
				j++
			}
			continue
		}
		if inStr {
			if c == '\\' && j+1 < len(src) {
				j++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if inChar {
			if c == '\\' && j+1 < len(src) {
				j++
				continue
			}
			if c == '\'' {
				inChar = false
			}
			continue
		}
		if c == '/' && j+1 < len(src) && src[j+1] == '/' {
			inLine = true
			j++
			continue
		}
		if c == '/' && j+1 < len(src) && src[j+1] == '*' {
			inBlock = true
			j++
			continue
		}
		if c == '"' {
			inStr = true
			continue
		}
		if c == '\'' {
			inChar = true
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return src[i : j+1], nil
			}
		}
	}
	return "", fmt.Errorf("unterminated brace block")
}

// lintBannedRow is one row of tartarus-lint's banned-library table
// (kBannedFacilities in checks_misra25.cpp, CP 8.20).
type lintBannedRow struct {
	Name, Kind, Rule, Guideline, Replacement, Header, Method string
	Tier0Only                                                bool
}

// key is the row's name as Replacements spells it: headers in angle brackets.
func (r lintBannedRow) key() string {
	if r.Kind == "HEADER" {
		return normalizeBannedName(r.Name)
	}
	return r.Name
}

// preCP820Banned are the names tartarus-lint banned before CP 8.20 (CP 7.27
// isBannedLibcName, CP 7.15 signal checks). The table may only grow: none of
// these may disappear (CP 8.20 "Do not remove an existing banned name").
var preCP820Banned = []string{
	"gets", "strcpy", "strcat", "sprintf", "vsprintf",
	"scanf", "fscanf", "sscanf", "vscanf", "vfscanf", "vsscanf",
	"atoi", "atol", "atof", "strtok", "rand", "srand",
	"system", "popen", "tmpnam", "mktemp", "setjmp", "longjmp",
	"signal", "raise", "<signal.h>",
}

// headerFacilities names, for a banned header with no replacement row, the
// facilities whose recorded gaps stand for it. <setjmp.h> is covered by the
// setjmp/longjmp gaps until CP 9.14 lands core/t_ctx; when those rows go,
// the header needs its own replacement row.
var headerFacilities = map[string][]string{
	"<setjmp.h>": {"setjmp", "longjmp"},
}

// bannedRuleForKind is the only rule each kind of table row may report.
var bannedRuleForKind = map[string][]string{
	"FUNCTION":  {"T-L1-BANNED-LIBC", "T-L1-NO-SIGNAL"},
	"HEADER":    {"T-L1-BANNED-HEADER"},
	"MACRO":     {"T-L1-BANNED-LIBC"},
	"CHAR_DATA": {"T-L1-BANNED-LIBC"},
}

// scanLintBannedTable parses kBannedFacilities, one row per line.
func scanLintBannedTable(repoRoot string) ([]lintBannedRow, error) {
	path := filepath.Join(repoRoot, "tools", "tartarus-lint", "src", "checks_misra25.cpp")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	src := string(b)
	idx := strings.Index(src, "kBannedFacilities[] =")
	if idx < 0 {
		return nil, fmt.Errorf("kBannedFacilities[] not found in %s", path)
	}
	block, err := extractBalancedBlock(src, idx)
	if err != nil {
		return nil, fmt.Errorf("kBannedFacilities[] block: %w", err)
	}
	rowRe := regexp.MustCompile(`^\s*\{"([^"]+)", BannedFacility::(FUNCTION|HEADER|MACRO|CHAR_DATA), "([^"]*)", "([^"]*)", "([^"]*)", "([^"]*)", "([^"]*)", (true|false)\},\s*$`)
	var rows []lintBannedRow
	seen := map[string]bool{}
	for n, line := range strings.Split(block, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "{\"") {
			continue
		}
		m := rowRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("kBannedFacilities line %d is not one row in the expected form: %q", n+1, t)
		}
		r := lintBannedRow{Name: m[1], Kind: m[2], Rule: m[3], Guideline: m[4], Replacement: m[5], Header: m[6], Method: m[7], Tier0Only: m[8] == "true"}
		id := r.Kind + " " + r.Name
		if seen[id] {
			return nil, fmt.Errorf("kBannedFacilities lists %s twice", id)
		}
		seen[id] = true
		ok := false
		for _, rule := range bannedRuleForKind[r.Kind] {
			ok = ok || rule == r.Rule
		}
		if !ok {
			return nil, fmt.Errorf("kBannedFacilities %s reports %s, want one of %v", id, r.Rule, bannedRuleForKind[r.Kind])
		}
		if (r.Replacement == "") != (r.Header == "") {
			return nil, fmt.Errorf("kBannedFacilities %s: replacement and header must both be set or both empty", id)
		}
		if r.Replacement == "" && r.Method == "" {
			return nil, fmt.Errorf("kBannedFacilities %s has neither a replacement nor a method in words", id)
		}
		rows = append(rows, r)
	}
	if len(rows) < len(preCP820Banned) {
		return nil, fmt.Errorf("kBannedFacilities has %d rows, fewer than the %d names banned before CP 8.20", len(rows), len(preCP820Banned))
	}
	return rows, nil
}

// scanLintBannedNames returns every name tartarus-lint bans: the
// banned-library table and the malloc family (isMallocFamilyName).
func scanLintBannedNames(repoRoot string) ([]string, error) {
	rows, err := scanLintBannedTable(repoRoot)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, r := range rows {
		found[r.key()] = true
	}
	for _, name := range preCP820Banned {
		if !found[normalizeBannedName(name)] {
			return nil, fmt.Errorf("banned name %q (banned before CP 8.20) is missing from kBannedFacilities", name)
		}
	}

	astPath := filepath.Join(repoRoot, "tools", "tartarus-lint", "src", "checks_ast.cpp")
	astBytes, err := os.ReadFile(astPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", astPath, err)
	}
	astSrc := string(astBytes)
	cmpNameRe := regexp.MustCompile(`\b(?:name|cname)\s*==\s*"([^"]+)"`)
	mIdx := strings.Index(astSrc, "bool isMallocFamilyName(")
	if mIdx < 0 {
		return nil, fmt.Errorf("isMallocFamilyName not found in %s", astPath)
	}
	mBlock, err := extractBalancedBlock(astSrc, mIdx)
	if err != nil {
		return nil, fmt.Errorf("isMallocFamilyName block: %w", err)
	}
	mallocCount := 0
	for _, m := range cmpNameRe.FindAllStringSubmatch(mBlock, -1) {
		found[normalizeBannedName(m[1])] = true
		mallocCount++
	}
	if mallocCount < 7 {
		return nil, fmt.Errorf("expected at least 7 malloc-family names in isMallocFamilyName, found %d", mallocCount)
	}

	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

// validateLintTableAgainstReplacements: every table row with a replacement
// names exactly the Replacements row's symbol, header and rule; every row
// without one is a CP 7.27 gap, or a header whose facilities are all gaps.
func validateLintTableAgainstReplacements(rows []lintBannedRow, repl []Replacement, gaps replacementGapsFile) error {
	gapSet := map[string]bool{}
	for _, g := range gaps.Gaps {
		gapSet[normalizeBannedName(g.Banned)] = true
	}
	byName := map[string]Replacement{}
	for _, r := range repl {
		byName[normalizeBannedName(r.Banned)] = r
	}
	for _, r := range rows {
		k := r.key()
		if r.Replacement == "" {
			if gapSet[k] {
				continue
			}
			members, ok := headerFacilities[k]
			if !ok {
				return fmt.Errorf("kBannedFacilities %s %s has no replacement and no gap", r.Kind, r.Name)
			}
			for _, f := range members {
				if !gapSet[f] {
					return fmt.Errorf("kBannedFacilities %s has no replacement row and its facility %s is no longer a gap: add a %s replacement row", k, f, k)
				}
			}
			continue
		}
		g, ok := byName[k]
		if !ok {
			return fmt.Errorf("kBannedFacilities %s %s names %s but internal/diag/replacements.go has no row", r.Kind, r.Name, r.Replacement)
		}
		name, where := g.target()
		if name != r.Replacement || where != r.Header || g.RuleID != r.Rule {
			return fmt.Errorf("kBannedFacilities %s %s = {%s, %s, %s}, replacements.go = {%s, %s, %s}",
				r.Kind, r.Name, r.Rule, r.Replacement, r.Header, g.RuleID, name, where)
		}
	}
	return nil
}

// stripCCommentsAndLiterals removes C/C++ comments and string/character
// literals, replacing them with spaces so declaration matching cannot match
// comments or string text.
func stripCCommentsAndLiterals(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			b.WriteByte(' ')
			for i += 2; i < len(src) && src[i] != '\n'; i++ {
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			b.WriteByte(' ')
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i+1 < len(src) && src[i] == '*' && src[i+1] == '/' {
				i++
			} else {
				i = len(src)
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			b.WriteByte(' ')
			for i++; i < len(src); i++ {
				if src[i] == '\\' && i+1 < len(src) {
					i++
					continue
				}
				if src[i] == quote {
					break
				}
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// stripPreprocessorAndBodies removes preprocessor directives (including
// backslash-continued lines) and brace-enclosed blocks ({ ... }) from already
// comment/literal-stripped C header text, leaving only file-scope declarations.
func stripPreprocessorAndBodies(src string) string {
	var noPP strings.Builder
	noPP.Grow(len(src))
	inPP := false
	atLineStart := true
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inPP {
			if c == '\\' && i+1 < len(src) && src[i+1] == '\n' {
				noPP.WriteByte('\n')
				i++
				continue
			}
			if c == '\n' {
				noPP.WriteByte('\n')
				inPP = false
				atLineStart = true
			}
			continue
		}
		if atLineStart && (c == ' ' || c == '\t' || c == '\r') {
			noPP.WriteByte(c)
			continue
		}
		if atLineStart && c == '#' {
			inPP = true
			atLineStart = false
			continue
		}
		atLineStart = (c == '\n')
		noPP.WriteByte(c)
	}

	s := noPP.String()
	var out strings.Builder
	out.Grow(len(s))
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '{' {
			depth++
			out.WriteByte(' ')
			continue
		}
		if c == '}' {
			if depth > 0 {
				depth--
			}
			out.WriteByte(' ')
			continue
		}
		if depth == 0 {
			out.WriteByte(c)
		}
	}
	return out.String()
}

// headerDeclaresSymbol reports whether headerSrc declares sym as a file-scope
// C function prototype (excluding comments, string literals, preprocessor
// macros, brace bodies, typedefs, and function-pointer declarators).
func headerDeclaresSymbol(headerSrc, sym string) bool {
	if sym == "" {
		return false
	}
	stripped := stripPreprocessorAndBodies(stripCCommentsAndLiterals(headerSrc))
	protoRe := regexp.MustCompile(`(?s)^[A-Za-z_][A-Za-z0-9_\s\*]*\b` + regexp.QuoteMeta(sym) + `\s*\([^)]*\)$`)
	for _, stmt := range strings.Split(stripped, ";") {
		s := strings.TrimSpace(stmt)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "typedef ") || strings.HasPrefix(s, "typedef\t") || strings.HasPrefix(s, "typedef\n") {
			continue
		}
		if protoRe.MatchString(s) {
			return true
		}
	}
	return false
}

func dogfoodSlices(repoRoot string) (map[string]bool, error) {
	b, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(b), "\\\n", " ")
	dfIdx := strings.Index(text, "\ndogfood:")
	if dfIdx < 0 {
		return nil, fmt.Errorf("dogfood target not found in Makefile")
	}
	re := regexp.MustCompile(`for\s+s\s+in\s+([^;]+);`)
	m := re.FindStringSubmatch(text[dfIdx:])
	if m == nil {
		return nil, fmt.Errorf("dogfood slice loop not found in Makefile")
	}
	slices := map[string]bool{}
	for _, tok := range strings.Fields(m[1]) {
		slices["core/"+tok] = true
	}
	return slices, nil
}

// mechanismBanned is the closed set of banned names a mechanism row may
// replace (Andrew, 2026-12-19, "Yes, for these three"; ledger L-074). Every
// other name needs a core/ symbol.
var mechanismBanned = map[string]bool{"setlocale": true, "localeconv": true, "strerror": true}

const mechanismExamples = "testdata/mechanism_ok/"

// loadMechanismIDs reads the ids in docs/misra/mechanisms.json.
func loadMechanismIDs(repoRoot string) (map[string]bool, error) {
	b, err := os.ReadFile(filepath.Join(repoRoot, "docs", "misra", "mechanisms.json"))
	if err != nil {
		return nil, err
	}
	var ms []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(b, &ms); err != nil {
		return nil, fmt.Errorf("mechanisms.json: %w", err)
	}
	ids := map[string]bool{}
	for _, m := range ms {
		ids[m.ID] = true
	}
	return ids, nil
}

// validateMechanismRow checks a row that names a mechanism instead of a
// core/ symbol: one of three names, a catalogued mechanism, and a Tier 0
// example slice with a test and a CBMC harness.
func validateMechanismRow(repoRoot string, r Replacement, mechIDs map[string]bool) error {
	if !mechanismBanned[r.Banned] {
		return fmt.Errorf("%q may not rest on a mechanism: only setlocale, localeconv and strerror may; name a core/ symbol", r.Banned)
	}
	if r.ReplacementSymbol != "" || r.Slice != "" || r.Header != "" {
		return fmt.Errorf("replacement row for %q names both a core/ symbol and a mechanism", r.Banned)
	}
	if r.RuleID == "" || r.Mechanism == "" || r.Example == "" {
		return fmt.Errorf("incomplete mechanism row for %q: %+v", r.Banned, r)
	}
	if !mechIDs[r.Mechanism] {
		return fmt.Errorf("%q names mechanism %q, which docs/misra/mechanisms.json does not list", r.Banned, r.Mechanism)
	}
	if !strings.HasPrefix(r.Example, mechanismExamples) || strings.Contains(r.Example, "..") {
		return fmt.Errorf("%q example %q must live under %s", r.Banned, r.Example, mechanismExamples)
	}
	return validateReplacementSlice(repoRoot, r.Example)
}

// validateReplacementSlice checks what every replacement slice carries: a
// Tier 0 manifest named after its directory, a lockfile, its declared tests
// and at least one CBMC harness.
func validateReplacementSlice(repoRoot, slice string) error {
	sliceDir := filepath.Join(repoRoot, filepath.FromSlash(slice))
	mBytes, err := os.ReadFile(filepath.Join(sliceDir, "tartarus.json"))
	if err != nil {
		return fmt.Errorf("replacement slice %s missing manifest: %w", slice, err)
	}
	var m sliceManifestInfo
	if err := json.Unmarshal(mBytes, &m); err != nil {
		return fmt.Errorf("replacement slice %s invalid manifest: %w", slice, err)
	}
	if wantName := filepath.Base(sliceDir); m.Name != wantName {
		return fmt.Errorf("replacement slice %s manifest name = %q, want %q", slice, m.Name, wantName)
	}
	if m.Compliance != "portable" {
		return fmt.Errorf("replacement slice %s has compliance %q, want Tier 0 \"portable\"", slice, m.Compliance)
	}
	lockPath := filepath.Join(sliceDir, ".tartarus-lock.json")
	if _, err := os.Stat(lockPath); err != nil {
		return fmt.Errorf("replacement slice %s missing lockfile %s: %w", slice, lockPath, err)
	}
	if len(m.Tests) == 0 {
		return fmt.Errorf("replacement slice %s declares no tests in tartarus.json", slice)
	}
	for _, tf := range m.Tests {
		if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(tf))); err != nil {
			return fmt.Errorf("replacement slice %s missing declared test %s: %w", slice, tf, err)
		}
	}
	harnesses := append([]string(nil), m.FormalHarnesses...)
	if m.FormalHarness != "" {
		harnesses = append(harnesses, m.FormalHarness)
	}
	if len(harnesses) == 0 {
		return fmt.Errorf("replacement slice %s declares no CBMC formal harness in tartarus.json", slice)
	}
	for _, fh := range harnesses {
		if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(fh))); err != nil {
			return fmt.Errorf("replacement slice %s missing declared CBMC harness %s: %w", slice, fh, err)
		}
	}
	return nil
}

func validateReplacementTable(repoRoot string, bannedFromLint []string, rows []Replacement, gaps replacementGapsFile) error {
	mechIDs, err := loadMechanismIDs(repoRoot)
	if err != nil {
		return err
	}
	rowByBanned := map[string]Replacement{}
	for _, r := range rows {
		key := normalizeBannedName(r.Banned)
		if key == "" {
			return fmt.Errorf("replacement row with empty Banned name: %+v", r)
		}
		if _, dup := rowByBanned[key]; dup {
			return fmt.Errorf("duplicate replacement row for %q", r.Banned)
		}
		if r.Mechanism != "" || r.Example != "" {
			if err := validateMechanismRow(repoRoot, r, mechIDs); err != nil {
				return err
			}
			rowByBanned[key] = r
			continue
		}
		if r.RuleID == "" || r.ReplacementSymbol == "" || r.Slice == "" || r.Header == "" {
			return fmt.Errorf("incomplete replacement row for %q: %+v", r.Banned, r)
		}
		if !strings.HasPrefix(r.Slice, "core/") || strings.Contains(r.Slice, "..") {
			return fmt.Errorf("replacement %q slice %q must live under core/", r.Banned, r.Slice)
		}
		if !strings.HasPrefix(r.Header, r.Slice+"/") || strings.Contains(r.Header, "..") {
			return fmt.Errorf("replacement %q header %q must live inside slice %q", r.Banned, r.Header, r.Slice)
		}
		rowByBanned[key] = r
	}

	gapByBanned := map[string]replacementGap{}
	for _, g := range gaps.Gaps {
		key := normalizeBannedName(g.Banned)
		if _, dup := gapByBanned[key]; dup {
			return fmt.Errorf("duplicate gap row for %q", g.Banned)
		}
		if _, inTable := rowByBanned[key]; inTable {
			return fmt.Errorf("banned name %q is in both Replacements and replacement_gaps.json; remove the gap row", g.Banned)
		}
		gapByBanned[key] = g
	}

	for _, name := range bannedFromLint {
		key := normalizeBannedName(name)
		_, hasRepl := rowByBanned[key]
		_, hasGap := gapByBanned[key]
		if members, ok := headerFacilities[key]; ok && !hasRepl && !hasGap {
			hasGap = true
			for _, f := range members {
				if _, g := gapByBanned[f]; !g {
					hasGap = false
				}
			}
		}
		if !hasRepl && !hasGap {
			return fmt.Errorf("banned lint name %q has neither a row in internal/diag/replacements.go nor an existing gap in replacement_gaps.json", name)
		}
	}

	dfSlices, err := dogfoodSlices(repoRoot)
	if err != nil {
		return err
	}

	headerCache := map[string]string{}
	checkedSlices := map[string]bool{}
	for _, r := range rows {
		if r.Mechanism != "" {
			continue
		}
		hdrSrc, ok := headerCache[r.Header]
		if !ok {
			hdrPath := filepath.Join(repoRoot, filepath.FromSlash(r.Header))
			hdrBytes, err := os.ReadFile(hdrPath)
			if err != nil {
				return fmt.Errorf("replacement %q header %s: %w", r.Banned, r.Header, err)
			}
			hdrSrc = string(hdrBytes)
			headerCache[r.Header] = hdrSrc
		}
		if !headerDeclaresSymbol(hdrSrc, r.ReplacementSymbol) {
			return fmt.Errorf("replacement %q symbol %q is not declared in %s", r.Banned, r.ReplacementSymbol, r.Header)
		}

		if checkedSlices[r.Slice] {
			continue
		}
		checkedSlices[r.Slice] = true

		if err := validateReplacementSlice(repoRoot, r.Slice); err != nil {
			return err
		}
		if !dfSlices[r.Slice] {
			return fmt.Errorf("replacement slice %s is not in Makefile dogfood list", r.Slice)
		}
	}
	return nil
}

func validateReplacementGaps(repoRoot string, cur replacementGapsFile, base *replacementGapsFile, rows []Replacement) error {
	if cur.SchemaVersion != 1 {
		return fmt.Errorf("replacement_gaps.json schema_version = %d, want 1", cur.SchemaVersion)
	}
	if strings.TrimSpace(cur.Policy) == "" {
		return fmt.Errorf("replacement_gaps.json missing policy")
	}

	inTable := map[string]bool{}
	for _, r := range rows {
		inTable[normalizeBannedName(r.Banned)] = true
	}

	baseSet := map[string]bool{}
	if base != nil {
		for _, g := range base.Gaps {
			baseSet[normalizeBannedName(g.Banned)] = true
		}
	}

	seen := map[string]bool{}
	for _, g := range cur.Gaps {
		key := normalizeBannedName(g.Banned)
		if key == "" || strings.TrimSpace(g.Reason) == "" {
			return fmt.Errorf("incomplete gap row: %+v", g)
		}
		if seen[key] {
			return fmt.Errorf("duplicate gap row %q", g.Banned)
		}
		seen[key] = true

		if !initialReplacementGaps[key] {
			return fmt.Errorf("gap row %q is not in the initial CP 7.27 gap set (shrink-only violation)", g.Banned)
		}
		if base != nil && !baseSet[key] {
			return fmt.Errorf("gap row %q was added relative to git base (shrink-only violation)", g.Banned)
		}
		if inTable[key] {
			return fmt.Errorf("gap row %q remains in replacement_gaps.json after its replacement was added to Replacements", g.Banned)
		}
		if strings.TrimSpace(g.PlannedSlice) != "" {
			plannedManifest := filepath.Join(repoRoot, filepath.FromSlash(g.PlannedSlice), "tartarus.json")
			if _, err := os.Stat(plannedManifest); err == nil {
				return fmt.Errorf("gap row %q remains in replacement_gaps.json although planned slice %s already exists", g.Banned, g.PlannedSlice)
			}
		}
	}
	return nil
}

func loadGitBaseGaps(repoRoot string) (*replacementGapsFile, error) {
	const rel = "internal/diag/replacement_gaps.json"
	for _, ref := range []string{"origin/main", "HEAD"} {
		cmd := exec.Command("git", "-C", repoRoot, "show", ref+":"+rel)
		out, err := cmd.Output()
		if err != nil {
			continue
		}
		var gf replacementGapsFile
		if err := json.Unmarshal(out, &gf); err != nil {
			return nil, fmt.Errorf("parse %s:%s: %w", ref, rel, err)
		}
		return &gf, nil
	}
	return nil, nil
}

func copyDirNoState(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == ".tartarus-state.json" {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func collectTransitiveCoreSlices(repoRoot string, roots []string) ([]string, error) {
	visited := map[string]bool{}
	var queue []string
	for _, s := range roots {
		if !visited[s] {
			visited[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		mPath := filepath.Join(repoRoot, filepath.FromSlash(cur), "tartarus.json")
		b, err := os.ReadFile(mPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", mPath, err)
		}
		var m sliceManifestInfo
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", mPath, err)
		}
		var deps []string
		deps = append(deps, m.Deps...)
		if m.Spill != nil {
			deps = append(deps, m.Spill.Deps...)
		}
		for _, dep := range deps {
			resolved := filepath.ToSlash(filepath.Clean(filepath.Join(cur, filepath.FromSlash(dep))))
			if strings.HasPrefix(resolved, "core/") && !visited[resolved] {
				visited[resolved] = true
				queue = append(queue, resolved)
			}
		}
	}
	out := make([]string, 0, len(visited))
	for s := range visited {
		out = append(out, s)
	}
	sort.Strings(out)
	return out, nil
}

func resolveTartarusBinAndImage(repoRoot string) (binPath, image string, ok bool) {
	binPath = strings.TrimSpace(os.Getenv("TARTARUS_BIN"))
	if binPath == "" {
		binPath = filepath.Join(repoRoot, "bin", "tartarus")
	}
	info, err := os.Stat(binPath)
	if err != nil || info.IsDir() {
		return "", "", false
	}
	image = strings.TrimSpace(os.Getenv("TARTARUS_IMAGE"))
	if image == "" {
		image = "tartarus:dev"
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return "", "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", image).Run(); err != nil {
		return "", "", false
	}
	return binPath, image, true
}

// TestReplacementInvariant (CP 7.27, Axiom 11, Q39) enforces that every banned
// library facility in tartarus-lint has either a verified replacement in
// core/ (with header declaration, manifest, tests, CBMC harness, lockfile,
// dogfood coverage, and passing tartarus check) or an entry in the shrink-only
// replacement_gaps.json, and that rule hints are built from the table with no
// strtol, explicit_allocator, or permit advice.
func TestReplacementInvariant(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	bannedFromLint, err := scanLintBannedNames(repoRoot)
	if err != nil {
		t.Fatalf("scan lint sources: %v", err)
	}
	gaps, err := loadReplacementGaps(filepath.Join(repoRoot, "internal", "diag", "replacement_gaps.json"))
	if err != nil {
		t.Fatalf("load replacement_gaps.json: %v", err)
	}

	if err := validateReplacementTable(repoRoot, bannedFromLint, Replacements, gaps); err != nil {
		t.Fatalf("replacement invariant failed: %v", err)
	}
	lintRows, err := scanLintBannedTable(repoRoot)
	if err != nil {
		t.Fatalf("scan kBannedFacilities: %v", err)
	}
	if err := validateLintTableAgainstReplacements(lintRows, Replacements, gaps); err != nil {
		t.Fatalf("lint table vs replacements.go: %v", err)
	}
	t.Run("rejects_table_drift", func(t *testing.T) {
		drift := append([]lintBannedRow(nil), lintRows...)
		for i := range drift {
			if drift[i].Name == "qsort" {
				drift[i].Replacement = "t_sort_search"
			}
		}
		if validateLintTableAgainstReplacements(drift, Replacements, gaps) == nil {
			t.Fatal("a table row naming a different symbol than replacements.go passed")
		}
		noSetjmpGap := replacementGapsFile{SchemaVersion: gaps.SchemaVersion}
		for _, g := range gaps.Gaps {
			if g.Banned != "setjmp" {
				noSetjmpGap.Gaps = append(noSetjmpGap.Gaps, g)
			}
		}
		if validateLintTableAgainstReplacements(lintRows, Replacements, noSetjmpGap) == nil {
			t.Fatal("<setjmp.h> passed without a replacement row after the setjmp gap was removed")
		}
	})

	// Verify generated hints and source files contain no forbidden terms.
	forbiddenRe := regexp.MustCompile(`strtol|explicit_allocator|DP-`)
	for _, rel := range []string{
		filepath.Join("internal", "diag", "rules.go"),
		filepath.Join("internal", "diag", "replacements.go"),
		filepath.Join("internal", "diag", "misra_map.go"),
	} {
		b, err := os.ReadFile(filepath.Join(repoRoot, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if forbiddenRe.Match(b) {
			t.Errorf("%s contains forbidden token matching %s", rel, forbiddenRe.String())
		}
	}
	for _, r := range lintRows {
		if forbiddenRe.MatchString(r.Method) || strings.Contains(strings.ToLower(r.Method), "permit") {
			t.Errorf("kBannedFacilities %s hint text contains a forbidden term: %q", r.Name, r.Method)
		}
	}
	for _, doc := range AllRules() {
		if forbiddenRe.MatchString(doc.Hint) {
			t.Errorf("rule %s Hint contains forbidden token: %q", doc.ID, doc.Hint)
		}
	}
	for _, ruleID := range []string{
		"T-L1-BANNED-LIBC", "T-L1-BANNED-HEADER", "T-L1-NO-MALLOC", "T-L1-NO-SIGNAL",
		"T-MISRA-21.3", "T-MISRA-21.5", "T-MISRA-21.6",
		"T-MISRA-21.7", "T-MISRA-21.8", "T-MISRA-21.9", "T-MISRA-21.10",
	} {
		doc, ok := LookupRule(ruleID)
		if !ok {
			t.Fatalf("LookupRule(%q) failed", ruleID)
		}
		for _, field := range []string{doc.Hint, doc.Rationale, doc.Example} {
			if forbiddenRe.MatchString(field) {
				t.Errorf("rule %s text contains forbidden token: %q", ruleID, field)
			}
		}
	}
	for _, r := range ReplacementsForRule("T-L1-BANNED-LIBC") {
		doc, _ := LookupRule("T-L1-BANNED-LIBC")
		name, where := r.target()
		if !strings.Contains(doc.Hint, name) || !strings.Contains(doc.Hint, where) {
			t.Errorf("T-L1-BANNED-LIBC hint missing %q (%s): %q", name, where, doc.Hint)
		}
	}
	for _, r := range ReplacementsForRule("T-L1-NO-MALLOC") {
		doc, _ := LookupRule("T-L1-NO-MALLOC")
		if !strings.Contains(doc.Hint, r.ReplacementSymbol) {
			t.Errorf("T-L1-NO-MALLOC hint missing %q: %q", r.ReplacementSymbol, doc.Hint)
		}
	}
	for _, r := range ReplacementsForRule("T-L1-BANNED-HEADER") {
		doc, _ := LookupRule("T-L1-BANNED-HEADER")
		if !strings.Contains(doc.Hint, r.ReplacementSymbol) {
			t.Errorf("T-L1-BANNED-HEADER hint missing %q: %q", r.ReplacementSymbol, doc.Hint)
		}
	}
	for _, r := range ReplacementsForRule("T-L1-NO-SIGNAL") {
		doc, _ := LookupRule("T-L1-NO-SIGNAL")
		if !strings.Contains(doc.Hint, r.ReplacementSymbol) {
			t.Errorf("T-L1-NO-SIGNAL hint missing %q: %q", r.ReplacementSymbol, doc.Hint)
		}
	}
	for _, tc := range []struct {
		ruleID string
		want   string
	}{
		{"T-MISRA-21.6", "t_host_read_file"},
		{"T-MISRA-21.7", "t_str_parse_i32"},
		{"T-MISRA-21.8", "t_host_exit_code"},
		{"T-MISRA-21.8", "getenv -> t_host_getenv"},
		{"T-MISRA-21.9", "t_sort_records"},
		{"T-MISRA-21.10", "t_os_clock_mono"},
	} {
		doc, ok := LookupRule(tc.ruleID)
		if !ok || !strings.Contains(doc.Hint, tc.want) {
			t.Errorf("%s hint missing %q: %q", tc.ruleID, tc.want, doc.Hint)
		}
	}

	// Non-vacuity: dropping a row or a header declaration must fail.
	t.Run("rejects_missing_row", func(t *testing.T) {
		trimmed := make([]Replacement, 0, len(Replacements)-1)
		for _, r := range Replacements {
			if r.Banned == "rand" {
				continue
			}
			trimmed = append(trimmed, r)
		}
		if err := validateReplacementTable(repoRoot, bannedFromLint, trimmed, gaps); err == nil {
			t.Fatal("validateReplacementTable passed after removing 'rand'")
		}
	})
	// Mechanism rows (CP 8.36, L-074): each mutation of a valid row must fail.
	t.Run("rejects_bad_mechanism_row", func(t *testing.T) {
		good, ok := LookupReplacement("strerror")
		if !ok || good.Mechanism == "" {
			t.Fatalf("strerror has no mechanism row: %+v", good)
		}
		mechIDs, err := loadMechanismIDs(repoRoot)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateMechanismRow(repoRoot, good, mechIDs); err != nil {
			t.Fatalf("the unchanged row was refused: %v", err)
		}
		for _, tc := range []struct {
			name, want string
			edit       func(*Replacement)
		}{
			{"fourth_name", "only setlocale, localeconv and strerror", func(r *Replacement) { r.Banned = "tmpfile" }},
			{"getenv", "only setlocale, localeconv and strerror", func(r *Replacement) { r.Banned = "getenv" }},
			{"unknown_mechanism", "does not list", func(r *Replacement) { r.Mechanism = "mech-none-such" }},
			{"no_mechanism", "incomplete", func(r *Replacement) { r.Mechanism = "" }},
			{"no_example", "incomplete", func(r *Replacement) { r.Example = "" }},
			{"missing_example", "missing manifest", func(r *Replacement) { r.Example = mechanismExamples + "none_such" }},
			{"example_elsewhere", "must live under", func(r *Replacement) { r.Example = "testdata/misra25/r21_19_20/pos_const_copy" }},
			{"symbol_as_well", "both a core/ symbol and a mechanism", func(r *Replacement) { r.ReplacementSymbol = "t_host_getenv" }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rows := append([]Replacement(nil), Replacements...)
				for i := range rows {
					if rows[i].Banned == "strerror" {
						tc.edit(&rows[i])
					}
				}
				if tc.name == "getenv" {
					kept := rows[:0]
					for _, r := range rows {
						if r.Banned != "getenv" || r.Mechanism != "" {
							kept = append(kept, r)
						}
					}
					rows = kept
				}
				err := validateReplacementTable(repoRoot, nil, rows, gaps)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want an error containing %q", err, tc.want)
				}
			})
		}
	})
	t.Run("rejects_bare_example", func(t *testing.T) {
		const example = mechanismExamples + "status_text"
		for _, tc := range []struct{ name, key, want string }{
			{"no_test", "tests", "declares no tests"},
			{"no_harness", "formal_harnesses", "declares no CBMC formal harness"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				dir := filepath.Join(root, filepath.FromSlash(example))
				if err := copyDirNoState(filepath.Join(repoRoot, filepath.FromSlash(example)), dir); err != nil {
					t.Fatal(err)
				}
				if err := validateReplacementSlice(root, example); err != nil {
					t.Fatalf("the unchanged example was refused: %v", err)
				}
				path := filepath.Join(dir, "tartarus.json")
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var m map[string]any
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				m[tc.key] = []string{}
				if b, err = json.Marshal(m); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := validateReplacementSlice(root, example); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want an error containing %q", err, tc.want)
				}
			})
		}
	})
	t.Run("rejects_missing_header_decl", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			src  string
			want bool
		}{
			{"comment_only", "/* t_prng_u32(p) in a comment only */\ntypedef int dummy_t;\n", false},
			{"unterminated_block_comment", "/* unterminated t_prng_u32(p)", false},
			{"string_literal", "const char *s = \"t_prng_u32(\";\n", false},
			{"macro_definition", "#define X(p) t_prng_u32(p)\n", false},
			{"fn_pointer_typedef", "typedef t_u32 (*t_prng_u32)(t_prng_t *p);\n", false},
			{"fn_type_typedef", "typedef t_u32 t_prng_u32(t_prng_t *p);\n", false},
			{"inline_body_call", "static inline t_u32 f(t_prng_t *p) { return t_prng_u32(p); }\n", false},
			{"valid_prototype", "t_u32 t_prng_u32(t_prng_t *p);\n", true},
			{"valid_multiline_prototype", "t_host_status_t t_host_getenv(const t_host_t *h, t_bytes_t name, t_u8 *out,\n                              t_u32 cap, t_u32 *len);\n", true},
		} {
			if got := headerDeclaresSymbol(tc.src, "t_prng_u32"); tc.name != "valid_multiline_prototype" && got != tc.want {
				t.Errorf("%s: headerDeclaresSymbol = %v, want %v", tc.name, got, tc.want)
			}
			if tc.name == "valid_multiline_prototype" && !headerDeclaresSymbol(tc.src, "t_host_getenv") {
				t.Errorf("%s: missed valid multiline C89 prototype", tc.name)
			}
		}
	})

	// Live or cached tartarus check for every unique replacement slice.
	t.Run("slice_check", func(t *testing.T) {
		binPath, image, ok := resolveTartarusBinAndImage(repoRoot)
		if !ok {
			t.Skip("bin/tartarus or Docker image not available; static invariant checks passed")
		}
		seen := map[string]bool{}
		var uniqueSlices []string
		for _, r := range Replacements {
			slice := r.Slice
			if r.Mechanism != "" {
				slice = r.Example
			}
			if !seen[slice] {
				seen[slice] = true
				uniqueSlices = append(uniqueSlices, slice)
			}
		}
		sort.Strings(uniqueSlices)

		tmpRoot := t.TempDir()
		copyReplacementSlices(t, repoRoot, tmpRoot, uniqueSlices)
		for _, s := range uniqueSlices {
			if err := checkReplacementSlice(binPath, image, filepath.Join(tmpRoot, filepath.FromSlash(s))); err != nil {
				t.Fatal(err)
			}
		}

		// An example that stops passing tartarus check fails the invariant.
		t.Run("rejects_broken_example", func(t *testing.T) {
			const example = mechanismExamples + "status_text"
			brokenRoot := t.TempDir()
			copyReplacementSlices(t, repoRoot, brokenRoot, []string{example})
			dir := filepath.Join(brokenRoot, filepath.FromSlash(example))
			src := filepath.Join(dir, "status_text.c")
			b, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			const guard = "n < cap"
			if strings.Count(string(b), guard) != 1 {
				t.Fatalf("%s: want exactly one %q to break", src, guard)
			}
			if err := os.WriteFile(src, []byte(strings.Replace(string(b), guard, "n <= cap", 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			err = checkReplacementSlice(binPath, image, dir)
			if err == nil || !strings.Contains(err.Error(), "L5-cbmc") {
				t.Fatalf("an example that writes one byte past the buffer: got %v, want a failure at L5-cbmc", err)
			}
		})
	})
}

// copyReplacementSlices copies the slices and the core/ slices they depend
// on from one tree to another.
func copyReplacementSlices(t *testing.T, from, to string, slices []string) {
	t.Helper()
	needed, err := collectTransitiveCoreSlices(from, slices)
	if err != nil {
		t.Fatalf("collect replacement slice deps: %v", err)
	}
	for _, s := range needed {
		if err := copyDirNoState(filepath.Join(from, filepath.FromSlash(s)), filepath.Join(to, filepath.FromSlash(s))); err != nil {
			t.Fatalf("copy %s: %v", s, err)
		}
	}
}

// checkReplacementSlice runs tartarus check on one slice; the error names
// the gates that failed.
func checkReplacementSlice(binPath, image, sliceDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, "check", sliceDir, "--phase", "verify", "--image", image, "--json")
	cmd.Env = os.Environ()
	if os.Getenv("TARTARUS_FORMAL_TIMEOUT") == "" {
		cmd.Env = append(cmd.Env, "TARTARUS_FORMAL_TIMEOUT=210")
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	name := filepath.Base(sliceDir)
	var rep Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		return fmt.Errorf("tartarus check %s failed (%v); non-JSON stdout:\n%s\nstderr:\n%s", name, runErr, stdout.String(), stderr.String())
	}
	if runErr != nil || rep.Status != StatusPass {
		var failed []string
		for _, g := range rep.Gates {
			if g.Status == StatusFail {
				failed = append(failed, g.Name)
			}
		}
		return fmt.Errorf("tartarus check %s status=%q err=%v failed gates %v\nstderr:\n%s", name, rep.Status, runErr, failed, stderr.String())
	}
	return nil
}

// TestReplacementGapsShrinkOnly (CP 7.27, Q39) enforces that
// internal/diag/replacement_gaps.json only shrinks (no row may be added) and
// no gap row remains once its replacement exists in Replacements or core/.
func TestReplacementGapsShrinkOnly(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	gapsPath := filepath.Join(repoRoot, "internal", "diag", "replacement_gaps.json")
	cur, err := loadReplacementGaps(gapsPath)
	if err != nil {
		t.Fatalf("load %s: %v", gapsPath, err)
	}
	base, err := loadGitBaseGaps(repoRoot)
	if err != nil {
		t.Fatalf("load git base gaps: %v", err)
	}
	if base == nil {
		t.Log("replacement_gaps.json not yet in git base (new file); using initial CP 7.27 ceiling")
	}
	if err := validateReplacementGaps(repoRoot, cur, base, Replacements); err != nil {
		t.Fatalf("replacement_gaps.json shrink-only check failed: %v", err)
	}

	t.Run("rejects_added_gap", func(t *testing.T) {
		grew := cur
		grew.Gaps = append(append([]replacementGap(nil), cur.Gaps...), replacementGap{
			Banned: "strcpy",
			Reason: "synthetic added gap",
		})
		if err := validateReplacementGaps(repoRoot, grew, base, Replacements); err == nil {
			t.Fatal("validateReplacementGaps accepted an added gap row")
		}
	})

	t.Run("rejects_readded_gap_against_base", func(t *testing.T) {
		smallerBase := &replacementGapsFile{
			SchemaVersion: 1,
			Policy:        cur.Policy,
			Gaps: []replacementGap{
				{Banned: "atof", Reason: "no decimal-float parser"},
			},
		}
		if err := validateReplacementGaps(repoRoot, cur, smallerBase, Replacements); err == nil {
			t.Fatal("validateReplacementGaps accepted rows absent from git base")
		}
	})

	t.Run("rejects_gap_already_replaced", func(t *testing.T) {
		withCtx := append(append([]Replacement(nil), Replacements...), Replacement{
			Banned:            "setjmp",
			RuleID:            "T-L1-BANNED-LIBC",
			ReplacementSymbol: "t_ctx_make",
			Slice:             "core/t_ctx",
			Header:            "core/t_ctx/t_ctx.h",
		})
		if err := validateReplacementGaps(repoRoot, cur, base, withCtx); err == nil {
			t.Fatal("validateReplacementGaps accepted a gap whose replacement already exists in Replacements")
		}
	})

	t.Run("rejects_gap_with_existing_planned_slice", func(t *testing.T) {
		stale := replacementGapsFile{
			SchemaVersion: 1,
			Policy:        cur.Policy,
			Gaps: []replacementGap{
				{Banned: "atof", Reason: "stale", PlannedSlice: "core/t_str"},
			},
		}
		if err := validateReplacementGaps(repoRoot, stale, nil, Replacements); err == nil {
			t.Fatal("validateReplacementGaps accepted a gap whose planned_slice already exists on disk")
		}
	})
}
