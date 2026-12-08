package fix

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const AssertFormRuleID = "T-L1-ASSERT-FORM"

// Tokenize comments and literals as units so their contents cannot start a
// rewrite or affect parenthesis balancing.
var assertionTokens = regexp.MustCompile(`(?m)^[ \t]*#(?:\\\n|[^\n\\]|\\[^\n])*|/\*(?:[^*]|\*+[^*/])*\*+/|//[^\n]*|"([^"\\]|\\.)*"|'([^'\\]|\\.)*'|[A-Za-z_][A-Za-z_0-9]*|<<=|>>=|==|!=|<=|>=|\|\||&&|<<|>>|[-+*/%&|^]=|[^[:space:]]`)
var standardAssertInclude = regexp.MustCompile(`^[ \t]*#[ \t]*include[ \t]*(?:<assert\.h>|"assert\.h")`)

var tartarusAssertInclude = regexp.MustCompile(`^[ \t]*#[ \t]*include[ \t]*(?:<tartarus\.h>|"tartarus\.h")`)

type assertionToken struct {
	text       string
	start, end int
}

// AttachAssertFormFixes produces opt-in migration edits for Tier 0 source.
// Applying them still goes through the ordinary contract-lock checks.
func AttachAssertFormFixes(rep *diag.Report, dir string, m *contract.Manifest) {
	if m.EffectiveCompliance() != contract.CompliancePortable || m.Mode == contract.ModeAdopted {
		return
	}
	boolean := make(map[string]map[[2]int]bool)
	for _, d := range rep.Diagnostics {
		if d.RuleID == AssertFormRuleID && d.Severity == "note" {
			file := RelPath(dir, d.File)
			if boolean[file] == nil {
				boolean[file] = make(map[[2]int]bool)
			}
			boolean[file][[2]int{d.Line, d.Column}] = true
		}
	}
	files := append(slices.Clone(m.AllSources()), m.Header)
	files = append(files, m.Tests...)
	files = append(files, m.FormalHarnesses...)
	files = append(files, m.Benches...)
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		if ext := filepath.Ext(file); ext == ".c" || ext == ".h" {
			body, err := os.ReadFile(filepath.Join(dir, file))
			if err == nil {
				rep.Diagnostics = append(rep.Diagnostics, assertFormEdits(file, body, boolean[filepath.ToSlash(file)])...)
			}
		}
	}
}

func assertFormEdits(file string, body []byte, boolean map[[2]int]bool) []diag.Diagnostic {
	var tokens []assertionToken
	var includes []assertionToken
	var result []diag.Diagnostic
	migratedStandard := 0
	hasTartarusHeader := false
	lines := lineStarts(body)
	position := func(offset int) (int, int) {
		line := sort.Search(len(lines), func(i int) bool { return lines[i] > offset })
		return line, offset - lines[line-1] + 1
	}
	add := func(start, end int, replacement string) {
		line, column := position(start)
		endLine, endColumn := position(end)
		result = append(result, diag.Diagnostic{
			Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: AssertFormRuleID,
			File: file, Line: line, Column: column, Message: "Migrate to t_assert.",
			Fixes: []diag.Fix{{
				ID: "assert-form", Applicability: diag.ApplicabilityMachine,
				Range:       diag.Range{StartLine: line, StartCol: column, EndLine: endLine, EndCol: endColumn},
				Replacement: replacement,
			}},
		})
	}
	for _, span := range assertionTokens.FindAllIndex(body, -1) {
		token := assertionToken{string(body[span[0]:span[1]]), span[0], span[1]}
		if span := standardAssertInclude.FindStringIndex(token.text); span != nil {
			token.end = token.start + span[1]
			includes = append(includes, token)
		}
		hasTartarusHeader = hasTartarusHeader || tartarusAssertInclude.MatchString(token.text)
		trim := strings.TrimSpace(token.text)
		if strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, "/*") || strings.HasPrefix(trim, "//") {
			continue
		}
		tokens = append(tokens, token)
	}
	for i := 1; i+2 < len(tokens); i++ {
		name := tokens[i].text
		if name != "T_ASSERT" && (name != "assert" || len(includes) == 0) {
			continue
		}
		if tokens[i+1].text != "(" || !assertionStatementStart(tokens[:i]) {
			continue
		}
		end := closingParen(tokens, i+1)
		if end <= i+2 || end+1 >= len(tokens) || tokens[end+1].text != ";" {
			continue
		}
		condition := string(bytes.TrimSpace(body[tokens[i+1].end:tokens[end].start]))
		line, column := position(tokens[i].start)
		if !boolean[[2]int{line, column}] && !hasBooleanOperator(tokens[i+2:end]) {
			condition = "(" + condition + ") != 0"
		}
		add(tokens[i].start, tokens[end].end, "t_assert("+condition+")")
		if name == "assert" {
			migratedStandard++
		}
		i = end
	}
	// Only replace the system header when all of its assertion invocations
	// were migrated. A remaining invocation may need a manual statement edit.
	if len(includes) > 0 {
		remaining := 0
		for i := 0; i+1 < len(tokens); i++ {
			if tokens[i].text == "assert" && tokens[i+1].text == "(" {
				remaining++
			}
		}

		if remaining == migratedStandard {
			for _, include := range includes {
				replacement := ""
				if !hasTartarusHeader {
					replacement = `#include "tartarus.h"`
					hasTartarusHeader = true
				}
				add(include.start, include.end, replacement)
			}
		}
	}
	return result
}

func assertionStatementStart(before []assertionToken) bool {
	switch before[len(before)-1].text {
	case "{", "}", ";", "else", "do":
		return true
	case ":":
		// A label may start a statement. A conditional arm may not.
		for i := len(before) - 2; i >= 0; i-- {
			switch before[i].text {
			case "?":
				return false
			case "{", "}", ";", ":":
				return true
			}
		}
	case ")":
		depth := 1
		for i := len(before) - 2; i > 0; i-- {
			switch before[i].text {
			case ")":
				depth++
			case "(":
				depth--
				if depth == 0 {
					switch before[i-1].text {
					case "if", "while", "for":
						return true
					default:
						return false
					}
				}
			}
		}
	}
	return false
}

func closingParen(tokens []assertionToken, open int) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// Recognize Boolean operators at the expression root. An arithmetic,
// assignment, bitwise, comma, or conditional root needs conversion.
func hasBooleanOperator(tokens []assertionToken) bool {
	for len(tokens) >= 2 && tokens[0].text == "(" && closingParen(tokens, 0) == len(tokens)-1 {
		tokens = tokens[1 : len(tokens)-1]
	}
	if len(tokens) == 1 {
		return tokens[0].text == "T_TRUE" || tokens[0].text == "T_FALSE"
	}
	root := 20
	boolean := false
	depth := 0
	for i, token := range tokens {
		switch token.text {
		case "(", "[":
			depth++
			continue
		case ")", "]":
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		precedence := 20
		switch token.text {
		case ",", "=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=", "?":
			return false
		case "||", "&&":
			precedence = 4
		case "|", "^", "&":
			precedence = 5
		case "==", "!=", "<", "<=", ">", ">=":
			precedence = 6
		case "<<", ">>", "+", "-", "*", "/", "%":
			precedence = 10
		case "!":
			if i == 0 {
				precedence = 15
			}
		}
		if precedence < root {
			root = precedence
			boolean = precedence == 4 || precedence == 6 || precedence == 15
		}
	}
	return boolean
}
