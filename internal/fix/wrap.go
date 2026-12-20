package fix

// Line-wrap fix producer (CP 8.41): T-L1-LINE-LEN, for comments only.
//
// A line that lies wholly inside one block comment can be broken at a blank
// without touching a token. Code, string and preprocessor lines never are:
// where to break those is a choice for a person.

import (
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// toolMarks are words in a comment that a tool reads. Some are read line by
// line (the stamp on line 1, for one), so such a comment is never reflowed.
var toolMarks = []string{"@tartarus-", "cppcheck-suppress", "NOLINT", "clang-format"}

// produceLineLen fixes one T-L1-LINE-LEN occurrence: the reported line breaks
// at its last blank at or before column 100, as often as it takes. What is
// added is line ends, indentation and the comment's own leading star. Nil when
// the line is not wholly inside one block comment, has no blank to break at, is
// laid out by hand (a table, a ruler, aligned columns), is in a comment a tool
// reads, or would push a SAFETY comment out of reach of the code it covers.
func produceLineLen(d diag.Diagnostic, src []byte) *diag.Fix {
	cs, ok := lexBraces(src)
	if !ok || d.Line < 1 || d.Line > len(cs.starts) {
		return nil
	}
	start, end := cs.starts[d.Line-1], cs.lineEnd(d.Line)
	line := strings.TrimRight(cs.text[start:end], " \t")
	if len(line) <= maxFixedLine {
		return nil
	}
	c, ok := cs.commentAround(start+len(cs.indent(d.Line)), start+len(line))
	if !ok {
		return nil
	}
	for _, mark := range toolMarks {
		if strings.Contains(c.text, mark) {
			return nil
		}
	}
	at, prefix, ok := cs.wrapPrefix(c, d.Line)
	if !ok || at >= len(line) || laidOut(line[at:]) {
		return nil
	}
	newline := "\n"
	if strings.HasPrefix(cs.text[end:], "\r\n") {
		newline = "\r\n"
	}
	wrapped, ok := wrapText(line[at:], at, prefix, newline)
	if !ok || cs.strandsSafety(d.Line, strings.Count(wrapped, "\n")) {
		return nil
	}
	return &diag.Fix{ID: "line-len-wrap-comment", Range: cs.span(start+at, end), Replacement: wrapped}
}

// strandsSafety reports whether `added` new lines after the given line would
// separate a "SAFETY:" from code it covers. T-L1-SAFETY-COMMENT looks for it on
// the line of a pointer cast or pointer arithmetic and the two lines above, so
// only a line holding a parenthesis, a plus or a minus can need it.
func (cs *csource) strandsSafety(line, added int) bool {
	const reach = 2
	for at := max(1, line-reach); at <= line; at++ {
		if !strings.Contains(cs.text[cs.starts[at-1]:cs.lineEnd(at)], "SAFETY:") {
			continue
		}
		for _, t := range cs.toks {
			l := cs.line(t.start)
			if t.kind == ctokPunct && strings.Contains("(+-", t.text) && l > line && l <= at+reach && l+added > at+reach {
				return true
			}
		}
	}
	return false
}

// commentAround returns the block comment that holds the bytes from..to whole.
// Comments on a preprocessor line belong to the directive and are not found.
func (cs *csource) commentAround(from, to int) (ctok, bool) {
	for _, c := range cs.comments {
		if c.start <= from && to <= c.end && strings.HasPrefix(c.text, "/*") {
			return c, true
		}
	}
	return ctok{}, false
}

// wrapPrefix returns the column offset at which the text of a line of comment c
// begins, and what a continuation line starts with. A middle or last line
// repeats its own indentation and star. The first line of a comment takes a
// star under the opener's, unless the comment's next line has none: then it
// takes that line's indentation.
func (cs *csource) wrapPrefix(c ctok, line int) (at int, prefix string, ok bool) {
	text := cs.text[cs.starts[line-1]:cs.lineEnd(line)]
	indent := cs.indent(line)
	at = len(indent)
	if cs.starts[line-1]+at == c.start {
		at += len("/*")
		at += len(text[at:]) - len(strings.TrimLeft(text[at:], "*!<")) // `/**`, `/*!`
		prefix = indent + " * "
		for next := line + 1; next <= cs.line(c.end-1); next++ {
			body := strings.TrimSpace(cs.text[cs.starts[next-1]:cs.lineEnd(next)])
			if body == "" {
				continue
			}
			if body[0] != '*' {
				prefix = cs.indent(next)
			}
			break
		}
	} else {
		prefix = indent
		if text[at] == '*' {
			at++
			if at == len(text) || text[at] != ' ' && text[at] != '\t' {
				return 0, "", false // `*/`, or a star that is part of the text
			}
			prefix += "*" + text[at:len(text)-len(strings.TrimLeft(text[at:], " \t"))]
		}
	}
	at += len(text[at:]) - len(strings.TrimLeft(text[at:], " \t"))
	if strings.HasPrefix(text[at:], "- ") {
		prefix += "  " // under the words of a list item, not under its dash
	}
	return at, prefix, true
}

// laidOut reports text whose blanks carry meaning: a tab or a wide gap that
// does not follow a sentence, a table border, or a ruler.
func laidOut(text string) bool {
	if strings.ContainsAny(text, "\t|") || strings.HasPrefix(text, "+") {
		return true
	}
	for i := 1; i+1 < len(text); i++ {
		if text[i] == ' ' && text[i+1] == ' ' && !strings.ContainsRune(".!?:", rune(text[i-1])) {
			return true
		}
	}
	for _, w := range strings.Fields(text) {
		if len(w) > 3 && strings.Trim(w, "-=*#_~+.") == "" {
			return true
		}
	}
	return false
}

// wrapText breaks text, which begins after `used` columns of its line, into
// lines of at most maxFixedLine columns. ok is false when a piece has no blank
// to break at.
func wrapText(text string, used int, prefix, newline string) (string, bool) {
	var out strings.Builder
	for used+len(text) > maxFixedLine {
		cut := -1
		for i := min(maxFixedLine-used, len(text)) - 1; i > 0; i-- {
			// A backslash at a line's end would splice the lines.
			if text[i] == ' ' && text[i-1] != ' ' && text[i-1] != '\\' {
				cut = i
				break
			}
		}
		if cut < 0 {
			return "", false
		}
		out.WriteString(text[:cut] + newline)
		text = strings.TrimLeft(text[cut:], " ")
		lead := prefix
		if bare := strings.TrimRight(prefix, " \t"); text == "*/" && strings.HasSuffix(bare, "*") {
			lead = strings.TrimSuffix(bare, "*") // the closer takes the star's place
		}
		out.WriteString(lead)
		used = len(lead)
	}
	return out.String() + text, true
}
