package export

import (
	"regexp"
	"slices"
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
	static     bool // it declares one name, with static
	name       string
	names      []string // the functions and objects it declares; none for a type
	fn         bool     // it declares a function
	refs       map[string]bool
}

// DigitSeparator reports whether the quote at text[i] divides the digits of a
// C23 or C++14 number (1'000) and opens no character literal (CP 9.13h).
func DigitSeparator(text string, i int) bool {
	inNumber := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	if i == 0 || i+1 >= len(text) || !inNumber(text[i-1]) || !inNumber(text[i+1]) {
		return false
	}
	start := i
	for start > 0 && (inNumber(text[start-1]) || text[start-1] == '.' || text[start-1] == '\'') {
		start--
	}
	return text[start] >= '0' && text[start] <= '9' || text[start] == '.'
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
		case b[i] == '\'' && DigitSeparator(src, i):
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
	reAfterDeclarator = regexp.MustCompile(`^(?:__attribute__|__asm__|__asm|asm)\b`)
	// (*name), (*const name)[2], (*(*name)(…)) and the function (*name(…))
	rePointerDeclarator = regexp.MustCompile(`^\(\s*\*(?:[\s*(]|(?:const|volatile|restrict)\b)*(` +
		cIdent + `)\s*([\[()])`)
	// t_u32 (name)(void), t_u32 (name), t_u32 ((name))[2]
	reParenthesized = regexp.MustCompile(`^\((?:\s|\()*(` + cIdent + `)\s*\)(?:\s|\))*([(\[]?)`)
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
				knr = knr || oldStyle(code[start:i])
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

// oldStyle reports whether a declaration up to its ';' is the head of an
// old-style definition. What an attribute follows is a declaration.
func oldStyle(code string) bool {
	code = plainTypes(code)
	m := reKnrPrefix.FindStringIndex(code)
	return m != nil && !reAfterDeclarator.MatchString(code[m[1]-1:])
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
	it.names, it.fn = declarators(it.code)
	if len(it.names) > 1 {
		// Several names stay together: the item is kept as a unit.
		for _, t := range toks {
			it.refs[it.code[t[0]:t[1]]] = true
		}
		for _, n := range it.names {
			delete(it.refs, n)
		}
		return
	}
	// The end of the name: of the one declarator, or of a type's tag, which
	// is the last identifier before the first '(', '[', '=', ';' or '{'.
	plain := plainTypes(it.code)
	nameEnd := strings.IndexAny(plain, "([=;{")
	if nameEnd >= 0 {
		if ptr := rePointerDeclarator.FindStringSubmatchIndex(plain[nameEnd:]); ptr != nil {
			nameEnd += ptr[3]
		}
	}
	if len(it.names) == 1 {
		it.name = it.names[0]
		nameEnd = len(it.code)
		it.static = it.hasStatic()
	} else {
		for _, t := range reIdent.FindAllStringIndex(plain, -1) {
			if t[1] <= nameEnd {
				it.name = plain[t[0]:t[1]]
			}
		}
	}
	if it.name == "" {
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

// hasStatic reports whether the item declares its names static: the word can
// stand after another, as in `volatile static t_u32 n;`.
func (it *cItem) hasStatic() bool {
	depth := 0
	for i := 0; i < len(it.code); i++ {
		switch c := it.code[i]; {
		case c == '{' || (depth == 0 && (c == '=' || c == ';')):
			return false
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0:
			if word := reIdent.FindString(it.code[i:]); word != "" && strings.HasPrefix(it.code[i:], word) {
				if word == "static" {
					return true
				}
				i += len(word) - 1
			}
		}
	}
	return false
}

var (
	reTag        = regexp.MustCompile(`\b(?:struct|union|enum)\b\s*(?:` + cIdent + `)?`)
	reAttribute  = regexp.MustCompile(`\b(?:__attribute__|__declspec|_Alignas|alignas)\s*\(`)
	reTypeOf     = regexp.MustCompile(`\b(?:typeof|__typeof|__typeof__|typeof_unqual|_BitInt|_Atomic)\s*\(`)
	reBrackets   = regexp.MustCompile(`\[\s*\[[^\]]*\]\s*\]`) // a C23 attribute
	cDeclKeyword = nameSet("static", "extern", "const", "volatile", "register", "auto", "inline", "restrict", "int", "char",
		"short", "long", "signed", "unsigned", "float", "double", "void", "_Bool", "typedef", "struct", "union", "enum")
	cStorage = nameSet("static", "extern", "const", "volatile", "register", "auto", "inline", "restrict", "_Noreturn", "_Thread_local",
		"__extension__", "__inline", "__inline__", "__const")
)

// plainTypes is code of the same length without C23 attributes and with a plain
// word for each type that has parentheses of its own, typeof(x) or _BitInt(8):
// their parentheses belong to no declarator (CP 9.13h).
func plainTypes(code string) string {
	code = reBrackets.ReplaceAllStringFunc(code, func(m string) string { return strings.Repeat(" ", len(m)) })
	b := []byte(blankSpans(code, reTypeOf, '(', ')'))
	for _, m := range reTypeOf.FindAllStringIndex(code, -1) {
		copy(b[m[0]:], "int")
	}
	return string(b)
}

// blankSpans blanks what each match of re starts in code: the match, and the
// block after it that open begins (the match itself can end in open).
func blankSpans(code string, re *regexp.Regexp, open, end byte) string {
	b := []byte(code)
	for at := 0; at < len(b); {
		m := re.FindIndex(b[at:])
		if m == nil {
			break
		}
		from, to := at+m[0], at+m[1]
		body := to
		if b[to-1] == open {
			body = to - 1
		}
		for body < len(b) && strings.IndexByte(" \t\r\n", b[body]) >= 0 {
			body++
		}
		if body < len(b) && b[body] == open {
			to = min(body+1+closing(string(b[body+1:]), open, end)+1, len(b))
		}
		for i := from; i < to; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		at = to
	}
	return string(b)
}

// closing returns the offset of the end that closes the block code is in, or
// len(code).
func closing(code string, open, end byte) int {
	depth := 1
	for i := range len(code) {
		switch code[i] {
		case open:
			depth++
		case end:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(code)
}

// declarators returns the functions and objects that a file-scope declaration
// or definition names, each declarator's (CP 9.13f), and whether it is a
// function. A type, a preprocessor line and a linkage block name none.
func declarators(code string) ([]string, bool) {
	if strings.HasPrefix(code, "#") || reIdent.FindString(code) == "typedef" {
		return nil, false
	}
	whole := code
	code = blankSpans(blankSpans(plainTypes(code), reAttribute, '(', ')'), reTag, '{', '}')
	var out []string
	fn := false
	from, depth, value := 0, 0, false // value: in an initializer
	take := func(end int) {
		if value {
			return
		}
		part := code[from:end]
		if at := strings.IndexAny(part, "([:"); at >= 0 {
			if ptr := rePointerDeclarator.FindStringSubmatch(part[at:]); ptr != nil {
				out = append(out, ptr[1])
				fn = fn || ptr[2] == "("
				return
			}
			// In t_u32 (name) the type stands before the parenthesis, in
			// t_u32 name(void) the type and the name.
			words := slices.DeleteFunc(reIdent.FindAllString(part[:at], -1), func(w string) bool { return cStorage[w] })
			typed := reTag.MatchString(whole[from:from+at]) || slices.ContainsFunc(words, func(w string) bool { return cDeclKeyword[w] })
			bare := len(words) == 0 || cDeclKeyword[words[len(words)-1]] || (len(words) == 1 && !typed)
			if m := reParenthesized.FindStringSubmatch(part[at:]); m != nil && !cDeclKeyword[m[1]] && (bare || m[2] == "(") {
				out = append(out, m[1])
				fn = fn || m[2] == "("
				return
			}
			fn = fn || part[at] == '('
			part = part[:at]
		}
		if ids := reIdent.FindAllString(part, -1); len(ids) > 0 && !cDeclKeyword[ids[len(ids)-1]] {
			out = append(out, ids[len(ids)-1])
		}
	}
	for i := 0; i < len(code); i++ {
		switch c := code[i]; {
		case c == '{' && depth == 0 && !value:
			take(i) // a function's body
			return out, fn
		case strings.IndexByte("([{", c) >= 0:
			depth++
		case strings.IndexByte(")]}", c) >= 0:
			depth--
		case depth > 0:
		case c == '=':
			take(i)
			value = true
		case c == ',' || c == ';':
			take(i)
			if c == ';' {
				return out, fn
			}
			value, from = false, i+1
		}
	}
	return out, fn
}

// reActsAlone finds the attributes of what works although nothing refers to it.
var reActsAlone = regexp.MustCompile(`__attribute__\s*\(\s*\((?:[^;{=]*?\W)?(?:__)?(constructor|destructor|used|retain|section)(?:__)?\b`)

// pruneUnusedStatics removes static functions, prototypes and objects that
// nothing external references, directly or through other statics, and the
// prototypes of the external functions in alsoPrune (CP 9.13f: assembly and
// runtime hooks) when nothing references them. A doc comment directly above a
// removed item goes with it.
func pruneUnusedStatics(src string, alsoPrune map[string]bool) string {
	items := splitTopLevel(src)
	byName := map[string][]int{}
	for i := range items {
		it := &items[i]
		if !it.static && alsoPrune[it.name] && strings.HasSuffix(it.code, ";") && strings.Contains(it.code, "(") {
			it.static = true
		}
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
		} else if reActsAlone.MatchString(it.code) {
			for _, j := range byName[it.name] { // its definition too
				mark(j)
			}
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
	return dropItems(src, func(i int, _ *cItem) bool { return !live[i] })
}

// dropItems removes the top-level items drop selects, each with the doc
// comment that sits directly above it, and closes the gaps they leave.
func dropItems(src string, drop func(int, *cItem) bool) string {
	items := splitTopLevel(src)
	var b strings.Builder
	last := 0
	for i := range items {
		it := &items[i]
		if !drop(i, it) {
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
