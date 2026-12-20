package fix

// Brace-structure fix producers (CP 8.40): Rule 15.6 (every branch and loop
// body is a compound statement) and Rule 15.7 (an if / else-if chain ends in
// an else).
//
// Both work on tokens, never on raw text, so a brace, parenthesis or keyword
// inside a string, character constant, comment or preprocessor line is never
// taken for code. Both only insert text: removing what was inserted gives the
// original file back.

import (
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// maxFixedLine is the T-L1-LINE-LEN limit: a fix that would pass it is declined.
const maxFixedLine = 100

type ctokKind int

const (
	ctokWord      ctokKind = iota // identifier, keyword or number
	ctokLiteral                   // string or character constant
	ctokPunct                     // one punctuation byte
	ctokDirective                 // a whole preprocessor line, continuations included
)

// ctok is one token of C source: its text and its half-open byte span.
type ctok struct {
	kind       ctokKind
	text       string
	start, end int
}

// csource is a tokenized C file. Comments are kept apart from the tokens.
type csource struct {
	text     string
	toks     []ctok
	comments []ctok
	starts   []int // byte offset at which each line begins
}

// lexBraces tokenizes src. ok is false when the file holds something this
// scanner will not reason about: a trigraph, a digraph, a C++ raw string, a line
// splice outside a directive, or an unterminated literal or comment.
func lexBraces(src []byte) (*csource, bool) {
	s := string(src)
	for _, c := range "=/'()!<>-" {
		if strings.Contains(s, "??"+string(c)) {
			return nil, false
		}
	}
	cs := &csource{text: s, starts: lineStarts(src)}
	lineHasToken := false
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			lineHasToken = false
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case strings.HasPrefix(s[i:], "/*"), strings.HasPrefix(s[i:], "//"):
			end, ok := commentEnd(s, i)
			if !ok {
				return nil, false
			}
			cs.comments = append(cs.comments, ctok{text: s[i:end], start: i, end: end})
			i = end
		case c == '#' && !lineHasToken:
			end, ok := directiveEnd(s, i)
			if !ok {
				return nil, false
			}
			cs.toks = append(cs.toks, ctok{ctokDirective, s[i:end], i, end})
			i = end
		case c == '"' || c == '\'':
			end, ok := literalEnd(s, i)
			if !ok || c == '"' && i > 0 && s[i-1] == 'R' {
				return nil, false
			}
			cs.toks = append(cs.toks, ctok{ctokLiteral, s[i:end], i, end})
			lineHasToken = true
			i = end
		case isWordByte(c):
			end := i
			for end < len(s) && isWordByte(s[end]) {
				end++
			}
			cs.toks = append(cs.toks, ctok{ctokWord, s[i:end], i, end})
			lineHasToken = true
			i = end
		case c == '\\', strings.HasPrefix(s[i:], "<%"), strings.HasPrefix(s[i:], "%>"), strings.HasPrefix(s[i:], "%:"):
			return nil, false
		default:
			cs.toks = append(cs.toks, ctok{ctokPunct, s[i : i+1], i, i + 1})
			lineHasToken = true
			i++
		}
	}
	return cs, true
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// commentEnd returns the offset just past the comment at i.
func commentEnd(s string, i int) (int, bool) {
	if s[i+1] == '*' {
		j := strings.Index(s[i+2:], "*/")
		return i + 2 + j + 2, j >= 0
	}
	end := len(s)
	if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
		end = i + j
	}
	line := strings.TrimSuffix(s[i:end], "\r")
	return i + len(line), !strings.HasSuffix(line, "\\")
}

// literalEnd returns the offset just past the string or character constant at i.
func literalEnd(s string, i int) (int, bool) {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '\n':
			return 0, false
		case s[i]:
			return j + 1, true
		}
	}
	return 0, false
}

// directiveEnd returns the offset of the newline that ends the directive at i:
// the first one not spliced away and not inside a comment.
func directiveEnd(s string, i int) (int, bool) {
	for j := i; j < len(s); j++ {
		switch {
		case s[j] == '\n':
			return j, true
		case s[j] == '\\' && strings.HasPrefix(s[j+1:], "\r\n"):
			j += 2
		case s[j] == '\\':
			j++
		case strings.HasPrefix(s[j:], "/*"):
			end, ok := commentEnd(s, j)
			if !ok {
				return 0, false
			}
			j = end - 1
		case s[j] == '"' || s[j] == '\'':
			// An apostrophe in an #error text is not a literal: step over it.
			if end, ok := literalEnd(s, j); ok {
				j = end - 1
			}
		}
	}
	return len(s), true
}

// is reports whether token i exists and is the code token text.
func (cs *csource) is(i int, text string) bool {
	return i >= 0 && i < len(cs.toks) && cs.toks[i].text == text &&
		(cs.toks[i].kind == ctokWord || cs.toks[i].kind == ctokPunct)
}

// line returns the 1-based line of a byte offset.
func (cs *csource) line(off int) int {
	return max(1, sort.SearchInts(cs.starts, off+1))
}

// lineEnd returns the offset just past the last byte of a line, its newline
// (and a carriage return before it) excluded.
func (cs *csource) lineEnd(line int) int {
	end := len(cs.text)
	if j := strings.IndexByte(cs.text[cs.starts[line-1]:], '\n'); j >= 0 {
		end = cs.starts[line-1] + j
	}
	if end > cs.starts[line-1] && cs.text[end-1] == '\r' {
		end--
	}
	return end
}

// indent returns the leading blanks of a line.
func (cs *csource) indent(line int) string {
	l := cs.text[cs.starts[line-1]:cs.lineEnd(line)]
	return l[:len(l)-len(strings.TrimLeft(l, " \t"))]
}

// span converts a half-open byte span into a diag.Range.
func (cs *csource) span(start, end int) diag.Range {
	sl, el := cs.line(start), cs.line(end)
	return diag.Range{StartLine: sl, StartCol: start - cs.starts[sl-1] + 1,
		EndLine: el, EndCol: end - cs.starts[el-1] + 1}
}

// closing returns the index of the token that closes the bracket at i, or -1
// when there is none or a preprocessor line sits inside.
func (cs *csource) closing(i int, open, shut string) int {
	depth := 0
	for j := i; j < len(cs.toks); j++ {
		switch {
		case cs.toks[j].kind == ctokDirective:
			return -1
		case cs.is(j, open):
			depth++
		case cs.is(j, shut):
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}

// opening is closing, walking backwards from the closing bracket at i.
func (cs *csource) opening(i int, open, shut string) int {
	depth := 0
	for j := i; j >= 0; j-- {
		switch {
		case cs.toks[j].kind == ctokDirective:
			return -1
		case cs.is(j, shut):
			depth++
		case cs.is(j, open):
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}

// controlWords start a statement that is not simple, or cannot start one.
var controlWords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true, "do": true, "switch": true, "case": true, "default": true,
}

// beforeOperand are the keywords an operand may follow directly.
var beforeOperand = map[string]bool{"return": true, "goto": true, "sizeof": true}

// --- Rule 15.6: a branch or loop body without braces -----------------------

// unbraced is one control header whose body has no braces: keyword is the
// keyword's token index, header the last token before the body (')', else, do).
type unbraced struct{ keyword, header int }

// produceMisra156 fixes one Rule 15.6 occurrence. Cppcheck reports the line of
// the keyword; for `do x; while (c);` that is the line of the while. The body
// must be one simple statement and the line must hold one unbraced body. A body
// on the header's line becomes `{ x; }`; a body on its own lines keeps them,
// with `{` at the end of the header and `}` on a new line under the keyword.
// Everything else returns nil: an empty body (the semicolon may be a slip), a
// body that is itself a control statement, a comment that would move, text
// after the statement, a body not indented under its header, a next statement
// indented as if it belonged to the body, a preprocessor line inside, or a macro that may expand to more than one
// statement (a macro from a header is recognized by its upper-case name only).
func produceMisra156(d diag.Diagnostic, src []byte) *diag.Fix {
	cs, ok := lexBraces(src)
	if !ok || d.Line < 1 || d.Line > len(cs.starts) {
		return nil
	}
	var found []unbraced
	for i, t := range cs.toks {
		if t.kind != ctokWord || cs.line(t.start) != d.Line {
			continue
		}
		u, isBody, ok := cs.unbracedAt(i)
		if !ok {
			return nil
		}
		if isBody {
			found = append(found, u)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return cs.wrapBody(found[0])
}

// unbracedAt looks at the token i: isBody is true when it is a control keyword
// Cppcheck reports for an unbraced body. ok is false when the code around it
// cannot be read.
func (cs *csource) unbracedAt(i int) (u unbraced, isBody, ok bool) {
	header := i
	switch cs.toks[i].text {
	case "else":
		if cs.is(i+1, "if") {
			return u, false, true // `else if` is the if's finding
		}
	case "if", "for", "while":
		if !cs.is(i+1, "(") {
			return u, false, false
		}
		if header = cs.closing(i+1, "(", ")"); header < 0 {
			return u, false, false
		}
	default:
		return u, false, true
	}
	if cs.is(header+1, "{") {
		return u, false, true
	}
	if cs.is(i, "while") && cs.is(header+1, ";") {
		do, braced := cs.doOf(i)
		if braced {
			return u, false, true
		}
		if do >= 0 {
			return unbraced{do, do}, true, true
		}
	}
	return unbraced{i, header}, true, true
}

// doOf finds the do that the while at i ends: its token index when its body is
// one unbraced statement, or braced when the body is a block. -1 and false: the
// while is a loop of its own.
func (cs *csource) doOf(i int) (do int, braced bool) {
	if cs.is(i-1, "}") {
		open := cs.opening(i-1, "{", "}")
		return -1, open > 0 && cs.is(open-1, "do")
	}
	if !cs.is(i-1, ";") {
		return -1, false
	}
	depth := 0
	for j := i - 2; j >= 0; j-- {
		switch {
		case cs.toks[j].kind == ctokDirective:
			return -1, false
		case cs.is(j, ")"):
			depth++
		case cs.is(j, "("):
			depth--
		case depth != 0:
		case cs.is(j, ";"), cs.is(j, "{"), cs.is(j, "}"):
			return -1, false
		case cs.is(j, "do"):
			return j, false
		}
	}
	return -1, false
}

// wrapBody builds the edit that puts braces around u's body.
func (cs *csource) wrapBody(u unbraced) *diag.Fix {
	first := u.header + 1
	last := cs.simpleStatement(first)
	if last < 0 {
		return nil
	}
	head, body, semi := cs.toks[u.header], cs.toks[first], cs.toks[last]
	headLine, bodyLine, lastLine := cs.line(head.end-1), cs.line(body.start), cs.line(semi.start)
	if cs.mayExpand(first, last, bodyLine != lastLine) || cs.nextLooksInside(u.keyword, last) {
		return nil
	}
	fix := &diag.Fix{ID: "misra-15.6-braces"}

	if bodyLine == headLine {
		// `if (a) x = 1;`: nothing may follow but the do's own while, and no
		// comment may sit next to the statement.
		rest := cs.text[semi.end:cs.lineEnd(lastLine)]
		isDo := cs.is(u.keyword, "do") && cs.is(last+1, "while") && cs.line(cs.toks[last+1].start) == lastLine
		if isDo {
			rest = cs.text[semi.end:cs.toks[last+1].start]
		}
		gap := cs.text[head.end:body.start]
		if lastLine != headLine || strings.TrimSpace(rest) != "" || strings.TrimSpace(gap) != "" {
			return nil
		}
		open := "{ "
		if gap == "" {
			open = " { "
		}
		if cs.lineEnd(lastLine)-cs.starts[lastLine-1]+len(open)+len(" }") > maxFixedLine {
			return nil
		}
		fix.Range = cs.span(body.start, semi.end)
		fix.Replacement = open + cs.text[body.start:semi.end] + " }"
		return fix
	}

	// The body has its own lines. It must be indented under the header: a flush
	// statement may be the next one, taken as the body of a branch left empty.
	if len(cs.indent(bodyLine)) <= len(cs.indent(cs.line(cs.toks[u.keyword].start))) {
		return nil
	}
	// The header line must end at the header, and
	// the statement's last line at the statement or at one comment, which stays
	// where it is, inside the braces.
	headEnd, end := cs.lineEnd(headLine), cs.lineEnd(lastLine)
	if strings.TrimSpace(cs.text[head.end:headEnd]) != "" || headEnd-cs.starts[headLine-1]+len(" {") > maxFixedLine {
		return nil
	}
	tail := strings.TrimSpace(cs.text[semi.end:end])
	if tail != "" && !cs.isOneComment(tail, semi.end, end) {
		return nil
	}
	newline := "\n"
	if strings.HasPrefix(cs.text[headEnd:], "\r\n") {
		newline = "\r\n"
	}
	fix.Range = cs.span(head.end, end)
	fix.Replacement = " {" + cs.text[head.end:end] + newline + cs.indent(cs.line(cs.toks[u.keyword].start)) + "}"
	return fix
}

// nextLooksInside reports whether the statement after the body is indented
// deeper than the header's line. It reads as part of the body but is not:
// which of the two the author meant is not this producer's to decide, and
// braces would hide the question.
func (cs *csource) nextLooksInside(keyword, last int) bool {
	next := last + 1
	for next < len(cs.toks) && cs.toks[next].kind == ctokDirective {
		next++
	}
	if next >= len(cs.toks) || cs.is(next, "}") {
		return false
	}
	outer := cs.indent(cs.line(cs.toks[keyword].start))
	line := cs.line(cs.toks[next].start)
	return line != cs.line(cs.toks[last].start) && len(cs.indent(line)) > len(outer)
}

// isOneComment reports whether text, the trimmed source between two offsets,
// is exactly one whole comment.
func (cs *csource) isOneComment(text string, from, to int) bool {
	for _, c := range cs.comments {
		if c.start >= from && c.end <= to && c.text == text {
			return true
		}
	}
	return false
}

// simpleStatement returns the index of the semicolon that ends the statement
// starting at token i, or -1 when it is not plainly one simple statement.
func (cs *csource) simpleStatement(i int) int {
	if i >= len(cs.toks) || cs.is(i, ";") || cs.is(i+1, ":") {
		return -1 // nothing, an empty body, or a label
	}
	depth := 0
	callParen := false // the '(' of the last depth-0 group follows an operand
	for j := i; j < len(cs.toks); j++ {
		t := cs.toks[j]
		switch {
		case t.kind == ctokDirective, cs.is(j, "{"), cs.is(j, "}"), t.kind == ctokWord && controlWords[t.text]:
			return -1
		case cs.is(j, "("):
			if depth == 0 {
				callParen = j > i && (cs.toks[j-1].kind == ctokWord && !beforeOperand[cs.toks[j-1].text] || cs.is(j-1, ")"))
			}
			depth++
		case cs.is(j, ")"):
			if depth--; depth < 0 {
				return -1
			}
		case depth > 0:
		case cs.is(j, ";"):
			return j
		case t.kind == ctokWord && j > i:
			// Two operands side by side (`BEGIN x`, `M(a) x`): a macro hides
			// something between them.
			prev := cs.toks[j-1]
			if prev.kind == ctokWord && !beforeOperand[prev.text] || cs.is(j-1, ")") && callParen {
				return -1
			}
		}
	}
	return -1
}

// mayExpand reports whether a macro in tokens first..last may expand to more
// than the one statement seen here. Suspects are an upper-case name standing
// alone as the statement (`SWAP(a, b);`) and a name this file defines with a
// statement in its body; when the statement spans several lines, any upper-case
// call and any name this file defines.
func (cs *csource) mayExpand(first, last int, severalLines bool) bool {
	defs := cs.localMacros()
	for j := first; j <= last; j++ {
		t := cs.toks[j]
		if t.kind != ctokWord {
			continue
		}
		risky, local := defs[t.text]
		if risky || severalLines && local {
			return true
		}
		if isUpperName(t.text) && (j == first && (cs.is(j+1, "(") || cs.is(j+1, ";")) || severalLines && cs.is(j+1, "(")) {
			return true
		}
	}
	return false
}

// isUpperName reports an identifier written the way macros are: at least one
// letter and no lower-case one.
func isUpperName(s string) bool {
	return strings.ToUpper(s) == s && strings.ToLower(s) != s && (s[0] < '0' || s[0] > '9')
}

// localMacros lists the names this file defines. The value is true when the
// definition could hold more than an expression: a semicolon, a brace, a
// control keyword or another name defined in this file.
func (cs *csource) localMacros() map[string]bool {
	defs := map[string]bool{}
	bodies := map[string][]ctok{}
	for _, t := range cs.toks {
		if t.kind != ctokDirective {
			continue
		}
		// Splices are blanks here; the text after '#' is lexed as code.
		text := strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(t.text[1:])
		rest, ok := strings.CutPrefix(strings.TrimLeft(text, " \t"), "define")
		if !ok {
			continue
		}
		line, ok := lexBraces([]byte(" " + strings.ReplaceAll(rest, "#", " ")))
		if !ok || len(line.toks) == 0 {
			// Unreadable: distrust every word in it.
			for _, w := range strings.FieldsFunc(rest, func(r rune) bool { return r > 0x7f || !isWordByte(byte(r)) }) {
				defs[w] = true
			}
			continue
		}
		defs[line.toks[0].text] = defs[line.toks[0].text]
		bodies[line.toks[0].text] = append(bodies[line.toks[0].text], line.toks[1:]...)
	}
	for name, body := range bodies {
		for _, t := range body {
			_, local := bodies[t.text]
			if t.text == ";" || t.text == "{" || t.text == "}" || t.kind == ctokWord && (controlWords[t.text] || local) {
				defs[name] = true
			}
		}
	}
	return defs
}

// --- Rule 15.7: an if / else-if chain without a final else -----------------

// produceMisra157 proposes the missing else of one Rule 15.7 occurrence.
// Cppcheck reports the line of the '}' that closes the last else-if block. The
// proposal is an empty branch with a comment, right after that brace. What the
// branch should do is the author's decision, so the rule's FixKind is
// suggested and `fix --apply` never writes it. Nil when the line closes two
// such blocks, when anything follows the brace on its line, or when the last
// branch has no braces yet (the 15.6 fix comes first).
func produceMisra157(d diag.Diagnostic, src []byte) *diag.Fix {
	cs, ok := lexBraces(src)
	if !ok || d.Line < 1 || d.Line > len(cs.starts) {
		return nil
	}
	const branch = " else { /* no action */ }"
	found := -1
	for i, t := range cs.toks {
		if cs.line(t.start) != d.Line || !cs.is(i, "}") || !cs.closesElseIf(i) {
			continue
		}
		if found >= 0 {
			return nil
		}
		found = i
	}
	if found < 0 || found+1 < len(cs.toks) && cs.toks[found+1].kind == ctokDirective {
		return nil // the next line may select between two endings of the chain
	}
	at, end := cs.toks[found].end, cs.lineEnd(d.Line)
	if strings.TrimSpace(cs.text[at:end]) != "" || end-cs.starts[d.Line-1]+len(branch) > maxFixedLine {
		return nil
	}
	return &diag.Fix{ID: "misra-15.7-final-else", Range: cs.span(at, at), Replacement: branch}
}

// closesElseIf reports whether the '}' at i closes the block of an else-if
// that no else follows.
func (cs *csource) closesElseIf(i int) bool {
	if cs.is(i+1, "else") {
		return false
	}
	open := cs.opening(i, "{", "}")
	if open < 1 || !cs.is(open-1, ")") {
		return false
	}
	paren := cs.opening(open-1, "(", ")")
	return paren > 1 && cs.is(paren-1, "if") && cs.is(paren-2, "else")
}
