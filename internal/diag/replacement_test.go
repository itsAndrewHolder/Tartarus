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

// scanLintBannedNames scans tools/tartarus-lint/src/ for every banned libc
// function, malloc-family function, and signal function/header checked by L1.
func scanLintBannedNames(repoRoot string) ([]string, error) {
	astPath := filepath.Join(repoRoot, "tools", "tartarus-lint", "src", "checks_ast.cpp")
	astBytes, err := os.ReadFile(astPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", astPath, err)
	}
	astSrc := string(astBytes)

	ppPath := filepath.Join(repoRoot, "tools", "tartarus-lint", "src", "checks_pp.cpp")
	ppBytes, err := os.ReadFile(ppPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ppPath, err)
	}
	ppSrc := string(ppBytes)

	found := map[string]bool{}
	quotedRe := regexp.MustCompile(`"([^"]+)"`)
	cmpNameRe := regexp.MustCompile(`\b(?:name|cname)\s*==\s*"([^"]+)"`)

	// 1. isBannedLibcName: kBanned[] string list.
	idx := strings.Index(astSrc, "bool isBannedLibcName(")
	if idx < 0 {
		return nil, fmt.Errorf("isBannedLibcName not found in %s", astPath)
	}
	fnBlock, err := extractBalancedBlock(astSrc, idx)
	if err != nil {
		return nil, fmt.Errorf("isBannedLibcName block: %w", err)
	}
	arrIdx := strings.Index(fnBlock, "kBanned[]")
	if arrIdx < 0 {
		return nil, fmt.Errorf("kBanned[] not found in isBannedLibcName")
	}
	arrBlock, err := extractBalancedBlock(fnBlock, arrIdx)
	if err != nil {
		return nil, fmt.Errorf("kBanned[] block: %w", err)
	}
	libcCount := 0
	for _, m := range quotedRe.FindAllStringSubmatch(arrBlock, -1) {
		found[normalizeBannedName(m[1])] = true
		libcCount++
	}
	if libcCount < 23 {
		return nil, fmt.Errorf("expected at least 23 banned libc names in isBannedLibcName, found %d", libcCount)
	}

	// 2. isMallocFamilyName: name == "..." comparisons.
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

	// 3. T-L1-NO-SIGNAL call-site checks in checks_ast.cpp.
	sigCallRe := regexp.MustCompile(`(?s)if\s*\(([^{]+)\)\s*\{\s*addDiag\("T-L1-NO-SIGNAL"`)
	sigCount := 0
	for _, m := range sigCallRe.FindAllStringSubmatch(astSrc, -1) {
		for _, cm := range cmpNameRe.FindAllStringSubmatch(m[1], -1) {
			found[normalizeBannedName(cm[1])] = true
			sigCount++
		}
	}
	if sigCount < 2 {
		return nil, fmt.Errorf("expected at least 2 signal call names for T-L1-NO-SIGNAL in %s, found %d", astPath, sigCount)
	}

	// 4. T-L1-NO-SIGNAL header check in checks_pp.cpp.
	sigHdrRe := regexp.MustCompile(`(?s)if\s*\(([^{]+signal\.h[^{]*)\)\s*\{[^}]*addDiag\("T-L1-NO-SIGNAL"`)
	hdrCount := 0
	for _, m := range sigHdrRe.FindAllStringSubmatch(ppSrc, -1) {
		for _, qm := range quotedRe.FindAllStringSubmatch(m[1], -1) {
			if strings.HasSuffix(qm[1], ".h") {
				found[normalizeBannedName(qm[1])] = true
				hdrCount++
			}
		}
	}
	if hdrCount < 1 {
		return nil, fmt.Errorf("expected <signal.h> include check in %s", ppPath)
	}

	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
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

func validateReplacementTable(repoRoot string, bannedFromLint []string, rows []Replacement, gaps replacementGapsFile) error {
	rowByBanned := map[string]Replacement{}
	for _, r := range rows {
		key := normalizeBannedName(r.Banned)
		if key == "" {
			return fmt.Errorf("replacement row with empty Banned name: %+v", r)
		}
		if _, dup := rowByBanned[key]; dup {
			return fmt.Errorf("duplicate replacement row for %q", r.Banned)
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

		sliceDir := filepath.Join(repoRoot, filepath.FromSlash(r.Slice))
		manifestPath := filepath.Join(sliceDir, "tartarus.json")
		mBytes, err := os.ReadFile(manifestPath)
		if err != nil {
			return fmt.Errorf("replacement slice %s missing manifest: %w", r.Slice, err)
		}
		var m sliceManifestInfo
		if err := json.Unmarshal(mBytes, &m); err != nil {
			return fmt.Errorf("replacement slice %s invalid manifest: %w", r.Slice, err)
		}
		wantName := filepath.Base(sliceDir)
		if m.Name != wantName {
			return fmt.Errorf("replacement slice %s manifest name = %q, want %q", r.Slice, m.Name, wantName)
		}
		lockPath := filepath.Join(sliceDir, ".tartarus-lock.json")
		if _, err := os.Stat(lockPath); err != nil {
			return fmt.Errorf("replacement slice %s missing lockfile %s: %w", r.Slice, lockPath, err)
		}
		if len(m.Tests) == 0 {
			return fmt.Errorf("replacement slice %s declares no tests in tartarus.json", r.Slice)
		}
		for _, tf := range m.Tests {
			if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(tf))); err != nil {
				return fmt.Errorf("replacement slice %s missing declared test %s: %w", r.Slice, tf, err)
			}
		}
		harnesses := append([]string(nil), m.FormalHarnesses...)
		if m.FormalHarness != "" {
			harnesses = append(harnesses, m.FormalHarness)
		}
		if len(harnesses) == 0 {
			return fmt.Errorf("replacement slice %s declares no CBMC formal harness in tartarus.json", r.Slice)
		}
		for _, fh := range harnesses {
			if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(fh))); err != nil {
				return fmt.Errorf("replacement slice %s missing declared CBMC harness %s: %w", r.Slice, fh, err)
			}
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
	for _, doc := range AllRules() {
		if forbiddenRe.MatchString(doc.Hint) {
			t.Errorf("rule %s Hint contains forbidden token: %q", doc.ID, doc.Hint)
		}
	}
	for _, ruleID := range []string{
		"T-L1-BANNED-LIBC", "T-L1-NO-MALLOC", "T-L1-NO-SIGNAL",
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
		if !strings.Contains(doc.Hint, r.ReplacementSymbol) {
			t.Errorf("T-L1-BANNED-LIBC hint missing %q: %q", r.ReplacementSymbol, doc.Hint)
		}
	}
	for _, r := range ReplacementsForRule("T-L1-NO-MALLOC") {
		doc, _ := LookupRule("T-L1-NO-MALLOC")
		if !strings.Contains(doc.Hint, r.ReplacementSymbol) {
			t.Errorf("T-L1-NO-MALLOC hint missing %q: %q", r.ReplacementSymbol, doc.Hint)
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
			if !seen[r.Slice] {
				seen[r.Slice] = true
				uniqueSlices = append(uniqueSlices, r.Slice)
			}
		}
		sort.Strings(uniqueSlices)

		allNeeded, err := collectTransitiveCoreSlices(repoRoot, uniqueSlices)
		if err != nil {
			t.Fatalf("collect replacement slice deps: %v", err)
		}
		tmpRoot := t.TempDir()
		for _, s := range allNeeded {
			src := filepath.Join(repoRoot, filepath.FromSlash(s))
			dst := filepath.Join(tmpRoot, filepath.FromSlash(s))
			if err := copyDirNoState(src, dst); err != nil {
				t.Fatalf("copy %s: %v", s, err)
			}
		}

		for _, s := range uniqueSlices {
			sliceDir := filepath.Join(tmpRoot, filepath.FromSlash(s))
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			cmd := exec.CommandContext(ctx, binPath, "check", sliceDir, "--phase", "verify", "--image", image, "--json")
			env := os.Environ()
			if os.Getenv("TARTARUS_FORMAL_TIMEOUT") == "" {
				env = append(env, "TARTARUS_FORMAL_TIMEOUT=120")
			}
			cmd.Env = env
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			runErr := cmd.Run()
			cancel()

			var rep Report
			if jerr := json.Unmarshal(stdout.Bytes(), &rep); jerr != nil {
				t.Fatalf("tartarus check %s failed (%v); non-JSON stdout:\n%s\nstderr:\n%s", s, runErr, stdout.String(), stderr.String())
			}
			if runErr != nil || rep.Status != StatusPass {
				t.Fatalf("tartarus check %s status=%q err=%v\nstderr:\n%s", s, rep.Status, runErr, stderr.String())
			}
		}
	})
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
