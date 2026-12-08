package export

import (
	"regexp"
	"strings"
)

// The amalgamated .c makes dependency functions and runtime helpers static.
// Instead of marking them with a __GNUC__ unused attribute, the exporter
// keeps only the statics the translation unit actually references
// (CP 5.11): pruneUnusedStatics drops every other static function,
// prototype and object, transitively.

type cItem struct {
	start, end int // byte span, leading doc comment included
	code       string
	static     bool
	name       string
	refs       map[string]bool
}

// blankCode replaces comments, string and character literals with spaces,
// keeping offsets, so the item scanner sees only code.
func blankCode(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			j := strings.Index(src[i+2:], "*/")
			end := len(b)
			if j >= 0 {
				end = i + 2 + j + 2
			}
			for k := i; k < end; k++ {
				if b[k] != '\n' {
					b[k] = ' '
				}
			}
			i = end - 1
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				b[i] = ' '
				i++
			}
		case b[i] == '"' || b[i] == '\'':
			q := b[i]
			j := i + 1
			for j < len(b) && b[j] != q && b[j] != '\n' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			for k := i + 1; k < j && k < len(b); k++ {
				b[k] = ' '
			}
			i = j
		}
	}
	return string(b)
}

const cIdent = `[A-Za-z_][A-Za-z0-9_]*`

var (
	reIdent     = regexp.MustCompile(cIdent)
	reKnrPrefix = regexp.MustCompile(`^[^(){};=]+\(\s*` + cIdent +
		`(?:\s*,\s*` + cIdent + `)*\s*\)\s*[A-Za-z_]`)
	rePointerDeclarator = regexp.MustCompile(`^\(\s*\*\s*(?:(?:const|volatile|restrict)\s+)*(` +
		cIdent + `)\s*[\[)]`)
)

// splitTopLevel cuts C source into top-level items: preprocessor lines,
// declarations ending in ';' and function definitions ending in '}'.
func splitTopLevel(src string) []cItem {
	code := blankCode(src)
	var items []cItem
	i := 0
	n := len(code)
	for i < n {
		for i < n && (code[i] == ' ' || code[i] == '\t' || code[i] == '\n' || code[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		start := i
		if code[i] == '#' {
			for i < n && code[i] != '\n' {
				if code[i] == '\\' && i+1 < n && code[i+1] == '\n' {
					i++
				}
				i++
			}
			items = append(items, cItem{start: start, end: i, code: code[start:i]})
			continue
		}
		depth := 0
		isFunc := false
		knr := false
		for i < n {
			c := code[i]
			if c == '{' {
				if depth == 0 {
					k := i - 1
					for k >= start && (code[k] == ' ' || code[k] == '\t' || code[k] == '\n' || code[k] == '\r') {
						k--
					}
					isFunc = knr || (k >= start && code[k] == ')')
				}
				depth++
			} else if c == '}' {
				depth--
				if depth == 0 && isFunc {
					i++
					break
				}
			} else if c == ';' && depth == 0 {
				// Old-style parameter declarations end in semicolons before
				// the function body. Keep those declarations with the body.
				knr = knr || reKnrPrefix.MatchString(code[start:i])
				if !knr {
					i++
					break
				}
			}
			i++
		}
		items = append(items, cItem{start: start, end: i, code: code[start:i]})
	}
	for k := range items {
		classifyItem(&items[k])
	}
	return items
}

func classifyItem(it *cItem) {
	it.refs = map[string]bool{}
	if strings.HasPrefix(it.code, "#") {
		for _, id := range reIdent.FindAllString(it.code, -1) {
			it.refs[id] = true
		}
		return
	}
	toks := reIdent.FindAllStringIndex(it.code, -1)
	if len(toks) == 0 {
		return
	}
	it.static = it.code[toks[0][0]:toks[0][1]] == "static"
	// The declarator name: the last identifier before the first '(', '[',
	// '=', ';' or '{' at nesting depth 0.
	nameEnd := -1
	for i := 0; i < len(it.code); i++ {
		c := it.code[i]
		if c == '(' {
			nameEnd = i
			if ptr := rePointerDeclarator.FindStringSubmatchIndex(it.code[i:]); ptr != nil {
				nameEnd = i + ptr[3]
			}
			break
		}
		if c == '[' || c == '=' || c == ';' || c == '{' {
			nameEnd = i
			break
		}
		if c == ',' {
			it.static = false // multiple declarators: keep
			return
		}
	}
	if nameEnd < 0 || (it.static && hasTopLevelComma(it.code)) {
		it.static = false
		return
	}
	for _, t := range toks {
		if t[1] <= nameEnd {
			it.name = it.code[t[0]:t[1]]
		}
	}
	if it.name == "" {
		it.static = false
		return
	}
	nameSeen := false
	for _, t := range toks {
		id := it.code[t[0]:t[1]]
		if id == it.name && !nameSeen && t[1] <= nameEnd {
			nameSeen = true
			continue
		}
		if id != it.name {
			it.refs[id] = true
		}
	}
}

// Keep declarations that introduce multiple names as a unit.
func hasTopLevelComma(code string) bool {
	depth := 0
	for _, c := range code {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

// pruneUnusedStatics removes static functions, prototypes and objects that
// nothing external references, directly or through other statics. A doc
// comment directly above a removed item goes with it.
func pruneUnusedStatics(src string) string {
	items := splitTopLevel(src)
	byName := map[string][]int{}
	for i, it := range items {
		if it.static {
			byName[it.name] = append(byName[it.name], i)
		}
	}
	live := make([]bool, len(items))
	var queue []int
	mark := func(i int) {
		if !live[i] {
			live[i] = true
			queue = append(queue, i)
		}
	}
	for i, it := range items {
		if !it.static {
			mark(i)
		}
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for ref := range items[i].refs {
			for _, j := range byName[ref] {
				mark(j)
			}
		}
	}
	var b strings.Builder
	last := 0
	for i, it := range items {
		if live[i] {
			continue
		}
		start := it.start
		// Take a doc comment that sits directly above (no blank line).
		for _, c := range precedingComments([]byte(src[:start]), start) {
			at := strings.LastIndex(src[:start], c)
			if at < last || strings.Contains(src[at+len(c):start], "\n\n") {
				break
			}
			lineStart := strings.LastIndexByte(src[:at], '\n') + 1
			if strings.TrimSpace(src[lineStart:at]) != "" {
				break // a trailing comment belongs to the preceding item
			}
			start = at
		}
		b.WriteString(src[last:start])
		last = it.end
	}
	b.WriteString(src[last:])
	out := b.String()
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}
	return out
}
