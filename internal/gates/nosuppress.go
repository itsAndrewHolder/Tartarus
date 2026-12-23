package gates

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
)

// L1-no-suppress (CP 2.11, Q39, Axiom 11): a Tier 0 slice may not silence a
// finding. Suppression markers live in comments (cppcheck-suppress, NOLINT)
// or in #pragma directives; text inside string and character literals is
// data and is never a marker.

var (
	commentMarkerRe = regexp.MustCompile(`cppcheck-suppress|NOLINT`)
	pragmaMarkerRe  = regexp.MustCompile(`^\s*#\s*pragma\s+(GCC\s+diagnostic|clang\s+diagnostic|warning)\b`)
)

// suppressionHit is one marker found in a file.
type suppressionHit struct {
	Line   int
	Marker string
}

// scanSuppressions returns the suppression markers in C source text.
func scanSuppressions(src string) []suppressionHit {
	var hits []suppressionHit
	lines := strings.Split(src, "\n")
	inBlock := false
	for i, text := range lines {
		lineNo := i + 1
		code, comments, stillBlock := splitCLine(text, inBlock)
		inBlock = stillBlock
		if m := pragmaMarkerRe.FindString(code); m != "" {
			hits = append(hits, suppressionHit{lineNo, strings.Join(strings.Fields(m), " ")})
			continue
		}
		if m := commentMarkerRe.FindString(comments); m != "" {
			hits = append(hits, suppressionHit{lineNo, m})
		}
	}
	return hits
}

// splitCLine separates one physical line into code (string and character
// literal contents blanked) and comment text, given whether the line starts
// inside a block comment. It returns the block-comment state at line end.
func splitCLine(text string, inBlock bool) (string, string, bool) {
	var code, comments strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case inBlock:
			if c == '*' && i+1 < len(text) && text[i+1] == '/' {
				inBlock = false
				i++
				code.WriteByte(' ')
				continue
			}
			comments.WriteByte(c)
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			inBlock = true
			i++
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			comments.WriteString(text[i+2:])
			return code.String(), comments.String(), false
		case c == '\'' && export.DigitSeparator(text, i):
			code.WriteByte(c)
		case c == '"' || c == '\'':
			q := c
			code.WriteByte(q)
			for i++; i < len(text) && text[i] != q; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			code.WriteByte(q)
		default:
			code.WriteByte(c)
		}
	}
	return code.String(), comments.String(), inBlock
}

// sliceTextFiles is the header, sources and tests a manifest names, and more,
// each with the files of the slice that it includes.
func sliceTextFiles(sliceDir string, m *contract.Manifest, more ...string) []string {
	files := []string{}
	seen := map[string]bool{}
	all := append(append([]string{m.Header}, m.AllSources()...), m.Tests...)
	all = append(append(all, m.GeneratedHeaders()...), more...)
	for _, f := range withIncluded(sliceDir, m, all) {
		if f == "" || seen[filepath.Clean(f)] {
			continue
		}
		seen[filepath.Clean(f)] = true
		files = append(files, filepath.Clean(f))
	}
	return files
}

// proofsAndBenches are the slice's C files that no shipped program holds.
func proofsAndBenches(m *contract.Manifest) []string {
	return slices.Concat(m.SpillFiles(), m.FormalModels, m.FormalHarnesses, m.Benches)
}

// withIncluded returns files and every other file of the slice that one of them
// includes, directly or through another. A private header stands in no list of
// the manifest, and what it holds is compiled all the same (CP 9.13h).
func withIncluded(sliceDir string, m *contract.Manifest, files []string) []string {
	var paths []string
	for _, f := range files {
		if f != "" {
			paths = append(paths, filepath.Join(sliceDir, filepath.Clean(f)))
		}
	}
	return append(slices.Clone(files), includedFiles(sliceDir, m, paths)...)
}

// includedFiles names the files of the slice that the files at paths include.
func includedFiles(sliceDir string, m *contract.Manifest, paths []string) []string {
	dirs := []string{sliceDir}
	for _, dir := range m.IncludeDirs {
		dirs = append(dirs, filepath.Join(sliceDir, dir))
	}
	var out []string
	for _, path := range resolveIncludes(paths, dirs) {
		if rel, err := filepath.Rel(sliceDir, path); err == nil && filepath.IsLocal(rel) {
			out = append(out, rel)
		}
	}
	return out
}

// runL1NoSuppress scans every C text of the slice, the files of its proofs,
// benchmarks and spill program with it (CP 9.13h): the analyzers read those too.
func runL1NoSuppress(a *account, m *contract.Manifest) verdict {
	start := time.Now()
	var v verdict
	for _, rel := range sliceTextFiles(a.sliceDir, m, proofsAndBenches(m)...) {
		text, ok := a.readText(rel, filepath.Join(a.sliceDir, rel))
		if !ok {
			continue
		}
		for _, h := range scanSuppressions(text) {
			v.diags = append(v.diags, diag.Diagnostic{
				Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
				Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
				Message: fmt.Sprintf("suppression marker %q: Tier 0 has no suppressions or deviations", h.Marker),
				Hint:    "Remove the marker and fix the code, or leave the finding visible.",
			})
		}
	}
	if len(v.diags) > 0 {
		v.summary = fmt.Sprintf("%d suppression marker(s)", len(v.diags))
	}
	v.ms = time.Since(start).Milliseconds()
	return v
}

// CountSuppressions returns the number of suppression markers in the slice's
// texts (the L1-no-suppress scan, host-side; used by `tartarus audit --locks`,
// CP 8.19).
func CountSuppressions(sliceDir string, m *contract.Manifest) int {
	return len(runL1NoSuppress(newAccount("L1-no-suppress", sliceDir, gatePlan{}), m).diags)
}
