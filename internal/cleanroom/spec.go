package cleanroom

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SpecFinding describes a single violation of the code-free spec format.
type SpecFinding struct {
	Line    int
	Message string
}

// RequiredSpecSections lists the five mandatory H2 sections (Rev 8.2 Q2).
var RequiredSpecSections = []struct {
	Label  string
	Prefix string
}{
	{Label: "Purpose", Prefix: "purpose"},
	{Label: "Public Contract & Invariants", Prefix: "public contract"},
	{Label: "Edge Cases & Error Semantics", Prefix: "edge cases"},
	{Label: "Black-Box Test Vectors", Prefix: "black-box test vectors"},
	{Label: "Out-of-Scope / Upstream Gaps", Prefix: "out-of-scope"},
}

var (
	reCPreprocessor = regexp.MustCompile(`(?m)(?:^|\s)#\s*(include|define|ifdef|ifndef|elif|endif|undef|pragma)\b`)
	reCCodeStmt     = regexp.MustCompile(`\b(typedef\s+struct|struct\s+[A-Za-z_][A-Za-z0-9_]*\s*\{|static\s+(const\s+)?[A-Za-z_][A-Za-z0-9_]*\s+[A-Za-z_][A-Za-z0-9_]*\s*\(|for\s*\([^)]*;[^)]*;[^)]*\)|while\s*\([^)]+\)\s*\{|switch\s*\([^)]+\)\s*\{|return\s+[^;]+;)`)
	reIdentWord     = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*\b`)
)

// ValidateSpec checks a clean-room Markdown spec against Rev 8.2 Q2:
//  1. All five required H2 sections are present.
//  2. No fenced C/C++/header code blocks (or unlabeled blocks containing C syntax).
//  3. No C preprocessor directives (#include, #define, etc.) or C statement/block syntax.
//  4. No coined/non-generic upstream internal identifiers (when upstreamIdents is provided).
func ValidateSpec(specText string, upstreamIdents map[string]bool) []SpecFinding {
	var findings []SpecFinding
	lines := strings.Split(strings.ReplaceAll(specText, "\r\n", "\n"), "\n")

	foundSections := make([]bool, len(RequiredSpecSections))
	inFence := false
	fenceLang := ""
	fenceStart := 0
	fenceHasCSyntax := false

	for i, raw := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)

		if strings.HasPrefix(trimmed, "```") {
			if !inFence {
				inFence = true
				fenceLang = strings.ToLower(strings.TrimSpace(strings.TrimLeft(trimmed, "`")))
				fenceStart = lineNo
				fenceHasCSyntax = false
				switch fenceLang {
				case "c", "cpp", "c++", "cc", "cxx", "h", "hpp":
					findings = append(findings, SpecFinding{
						Line:    lineNo,
						Message: fmt.Sprintf("fenced %q code block is forbidden in a clean-room spec", fenceLang),
					})
				}
			} else {
				if fenceLang == "" && fenceHasCSyntax {
					findings = append(findings, SpecFinding{
						Line:    fenceStart,
						Message: "unfenced/unlabeled code block contains C syntax (forbidden in a clean-room spec)",
					})
				}
				inFence = false
				fenceLang = ""
				fenceHasCSyntax = false
			}
			continue
		}

		if !inFence && strings.HasPrefix(trimmed, "## ") {
			heading := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")))
			headingNorm := strings.ReplaceAll(heading, " ", "-")
			for idx, req := range RequiredSpecSections {
				reqNorm := strings.ReplaceAll(req.Prefix, " ", "-")
				if strings.HasPrefix(heading, req.Prefix) || strings.HasPrefix(headingNorm, reqNorm) {
					foundSections[idx] = true
				}
			}
		}

		if reCPreprocessor.MatchString(raw) {
			findings = append(findings, SpecFinding{
				Line:    lineNo,
				Message: "C preprocessor directive is forbidden in a clean-room spec",
			})
			if inFence {
				fenceHasCSyntax = true
			}
		}

		if reCCodeStmt.MatchString(raw) {
			if inFence {
				fenceHasCSyntax = true
			} else {
				findings = append(findings, SpecFinding{
					Line:    lineNo,
					Message: "C statement/control-flow syntax is forbidden in a clean-room spec",
				})
			}
		}

		if len(upstreamIdents) > 0 {
			seenOnLine := map[string]bool{}
			for _, w := range reIdentWord.FindAllString(raw, -1) {
				if seenOnLine[w] {
					continue
				}
				if upstreamIdents[w] {
					seenOnLine[w] = true
					findings = append(findings, SpecFinding{
						Line:    lineNo,
						Message: fmt.Sprintf("upstream internal identifier %q is forbidden in a clean-room spec", w),
					})
				}
			}
		}
	}

	for idx, req := range RequiredSpecSections {
		if !foundSections[idx] {
			findings = append(findings, SpecFinding{
				Line:    1,
				Message: fmt.Sprintf("missing required section \"## %s\"", req.Label),
			})
		}
	}

	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		return findings[i].Message < findings[j].Message
	})
	return findings
}

// ExtractUpstreamSpecDenylist extracts coined/non-generic identifiers from
// upstream C/H source text that must not appear in a clean-room spec.
func ExtractUpstreamSpecDenylist(upstreamSources []string) map[string]bool {
	deny := make(map[string]bool)
	for _, src := range upstreamSources {
		_, idents := lexC(src)
		for id := range idents {
			if isCoinedSpecIdentifier(id) {
				deny[id] = true
			}
		}
	}
	return deny
}

func isCoinedSpecIdentifier(id string) bool {
	if len(id) < 4 {
		return false
	}
	low := strings.ToLower(id)
	if cKeywords[low] || genericIdents[low] || specAllowedGenericWords[low] {
		return false
	}
	// Require either an underscore (compound symbol like jsmn_alloc_token, JSMN_STRICT)
	// or a non-dictionary-like identifier >= 6 chars (e.g. toksuper, toknext).
	if strings.Contains(id, "_") {
		return true
	}
	return len(id) >= 6
}

// specAllowedGenericWords are ordinary English/domain words that may appear in
// prose in a behavioural spec even if they also appear as identifiers upstream.
var specAllowedGenericWords = map[string]bool{
	"object": true, "array": true, "string": true, "primitive": true,
	"undefined": true, "number": true, "boolean": true, "tokens": true,
	"token": true, "parser": true, "parent": true, "length": true,
	"buffer": true, "output": true, "input": true, "result": true,
	"status": true, "format": true, "offset": true, "cursor": true,
	"escape": true, "escaped": true, "header": true, "source": true,
	"strict": true, "memory": true, "return": true, "digest": true,
	"blocks": true, "rounds": true, "schedule": true, "padding": true,
	"capacity": true, "overflow": true, "invalid": true, "partial": true,
	"nested": true, "nesting": true, "values": true, "fields": true,
	"bounds": true, "checks": true, "handle": true, "errors": true,
	"limits": true, "counts": true, "states": true, "writes": true,
	"vector": true, "vectors": true, "normal": true, "simple": true,
	"static": true, "public": true, "single": true, "double": true,
	"signed": true, "unsigned": true, "struct": true, "sizeof": true,
	"unicode": true, "surrogate": true, "control": true, "whitespace": true,
	"delimiter": true, "delimiters": true, "hexadecimal": true,
}
