package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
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

// sliceSuppressionFiles is the header, sources and tests a manifest names.
func sliceSuppressionFiles(m *contract.Manifest) []string {
	files := []string{}
	seen := map[string]bool{}
	all := append(append([]string{m.Header}, m.AllSources()...), m.Tests...)
	all = append(all, m.GeneratedHeaders()...)
	for _, f := range all {
		if f == "" || seen[filepath.Clean(f)] {
			continue
		}
		seen[filepath.Clean(f)] = true
		files = append(files, filepath.Clean(f))
	}
	return files
}

func runL1NoSuppress(sliceDir string, m *contract.Manifest) gateOutput {
	start := time.Now()
	g := diag.GateResult{Name: "L1-no-suppress", Status: diag.StatusPass}
	var ds []diag.Diagnostic
	for _, rel := range sliceSuppressionFiles(m) {
		b, err := os.ReadFile(filepath.Join(sliceDir, rel))
		if err != nil {
			continue // missing files are T-L0-MANIFEST's job
		}
		for _, h := range scanSuppressions(string(b)) {
			ds = append(ds, diag.Diagnostic{
				Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
				Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
				Message: fmt.Sprintf("suppression marker %q: Tier 0 has no suppressions or deviations", h.Marker),
				Hint:    "Remove the marker and fix the code, or leave the finding visible.",
			})
		}
	}
	if len(ds) > 0 {
		g.Status = diag.StatusFail
		g.Summary = fmt.Sprintf("%d suppression marker(s)", len(ds))
	}
	g.DurationMs = time.Since(start).Milliseconds()
	return gateOutput{Gate: g, Diags: ds}
}

// CountSuppressions returns the number of suppression markers in the slice's
// header, sources and tests (the L1-no-suppress scan, host-side; used by
// `tartarus audit --locks`, CP 8.19).
func CountSuppressions(sliceDir string, m *contract.Manifest) int {
	return len(runL1NoSuppress(sliceDir, m).Diags)
}
