package diag

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A type a public header declares is part of the project's interface, so
// whether it is used (MISRA C:2025 Rule 2.3) is a question about the whole
// tree, not about the one translation unit an analyser was given (Andrew's
// ruling of 2026-12-11, STATE.md "Found during CP 7.13d", option (a)): the
// runtime files scripts/lint-runtimes.sh lints include include/*.h but use
// only some of its types, and the slices under core/ use the rest. This file
// answers that question from the sources; `tartarus misra-findings` applies
// it. A public-header type that nothing in the tree uses is still reported.

// TypeSite is where an analyser reported an unused type: a file relative to
// the tree root and a 1-based line inside the declaration.
type TypeSite struct {
	File string
	Line int
}

// IsPublicHeader reports whether rel (relative to the tree root, forward
// slashes) is a header under include/: the public headers and their
// generated per-lane copies.
func IsPublicHeader(rel string) bool {
	return strings.HasPrefix(rel, "include/") && strings.HasSuffix(rel, ".h")
}

// cTok is one token of C text: an identifier or one punctuation byte.
type cTok struct {
	text string
	line int
}

// cTokens returns the identifiers and punctuation of C text outside comments
// and string or character literals, each with its 1-based line. Numbers are
// dropped.
func cTokens(src string) []cTok {
	var toks []cTok
	isID := func(c byte) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	line := 1
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			line++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return toks
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 3
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				return toks
			}
			i += end - 1 // the newline is counted by the next turn
		case c == '"' || c == '\'':
			for i++; i < len(src) && src[i] != c && src[i] != '\n'; i++ {
				if src[i] == '\\' {
					i++
					if i < len(src) && src[i] == '\n' {
						line++
					}
				}
			}
			if i < len(src) && src[i] == '\n' {
				line++
			}
		case isID(c):
			j := i
			for j < len(src) && isID(src[j]) {
				j++
			}
			if c < '0' || c > '9' {
				toks = append(toks, cTok{src[i:j], line})
			}
			i = j - 1
		default:
			toks = append(toks, cTok{src[i : i+1], line})
		}
	}
	return toks
}

// typedefDecl is one typedef declaration in a token stream: the tokens
// toks[first..last] (from the typedef keyword to its semicolon) and the
// names it declares (empty when the declarator could not be read).
type typedefDecl struct {
	first, last int
	names       []string
}

// typedefDecls finds every typedef declaration in toks.
func typedefDecls(toks []cTok) []typedefDecl {
	var out []typedefDecl
	for i := 0; i < len(toks); i++ {
		if toks[i].text != "typedef" {
			continue
		}
		// The declaration ends at the first semicolon outside braces; the
		// declarators are its tokens outside every brace body.
		depth := 0
		end := -1
		var decl []string
		for j := i + 1; j < len(toks); j++ {
			t := toks[j].text
			if t == "{" {
				depth++
				continue
			}
			if t == "}" {
				depth--
				continue
			}
			if depth > 0 {
				continue
			}
			if t == ";" {
				end = j
				break
			}
			decl = append(decl, t)
		}
		if end < 0 {
			return out // unterminated: nothing more can be read
		}
		out = append(out, typedefDecl{first: i, last: end, names: typedefNames(decl)})
		i = end
	}
	return out
}

// typedefNames returns the names a typedef's declarators declare (decl is
// the declaration's tokens outside brace bodies, without the keyword and the
// semicolon), or nil when any declarator is not understood: the caller then
// leaves the finding alone.
func typedefNames(decl []string) []string {
	isName := func(s string) bool {
		c := s[0]
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	// Split on commas outside parentheses and brackets.
	var segs [][]string
	var cur []string
	depth := 0
	for _, t := range decl {
		switch t {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
		}
		if t == "," && depth == 0 {
			segs = append(segs, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	segs = append(segs, cur)
	var names []string
	for _, seg := range segs {
		// A compiler extension in the declarator (__attribute__, __far) is
		// not read: its own identifier could be taken for the name.
		for _, t := range seg {
			if strings.HasPrefix(t, "__") {
				return nil
			}
		}
		name := ""
		paren := -1
		for k, t := range seg {
			if t == "(" {
				paren = k
				break
			}
		}
		switch {
		case paren < 0:
			// `T name` or `T name[N]`: the last identifier before a bracket.
			for _, t := range seg {
				if t == "[" {
					break
				}
				if isName(t) {
					name = t
				}
			}
		default:
			// `T (*name)(...)`: the identifier inside the first parentheses;
			// `T name(...)`: the identifier before them.
			k := paren + 1
			for k < len(seg) && seg[k] == "*" {
				k++
			}
			if k+1 < len(seg) && isName(seg[k]) && seg[k+1] == ")" {
				name = seg[k]
			} else if paren > 0 && isName(seg[paren-1]) {
				name = seg[paren-1]
			}
		}
		if name == "" {
			return nil
		}
		names = append(names, name)
	}
	return names
}

// typeUseSkipDir reports whether a directory is left out of the tree walk:
// hidden directories (.git, .tartarus) and the build outputs bin and build,
// none of which holds project source.
func typeUseSkipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "bin" || name == "build"
}

// isCSourceName reports whether a file name is C or C++ source or header.
func isCSourceName(name string) bool {
	switch filepath.Ext(name) {
	case ".c", ".h", ".cc", ".cpp", ".cxx", ".hh", ".hpp":
		return true
	}
	return false
}

// PublicTypesUsedInTree reports, for each site, whether the typedef declared
// there is used anywhere in the C and C++ files under root. A use is the
// type's name as an identifier outside comments and literals and outside
// every typedef declaration that declares that name (the declaration itself,
// and the same declaration in a generated copy of the header, are not uses).
// A site is false when it is not inside a typedef declaration, when the
// declaration's name cannot be read, or when any name it declares is unused:
// only a declaration known to be used silences a finding.
func PublicTypesUsedInTree(root string, sites []TypeSite) (map[TypeSite]bool, error) {
	out := make(map[TypeSite]bool, len(sites))
	siteNames := map[TypeSite][]string{}
	uses := map[string]int{}
	for _, s := range sites {
		if _, done := siteNames[s]; done {
			continue
		}
		siteNames[s] = nil
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(s.File)))
		if err != nil {
			return nil, err
		}
		toks := cTokens(string(src))
		for _, d := range typedefDecls(toks) {
			if toks[d.first].line <= s.Line && s.Line <= toks[d.last].line {
				siteNames[s] = d.names
				for _, n := range d.names {
					uses[n] = 0
				}
				break
			}
		}
	}
	if len(uses) == 0 {
		return out, nil
	}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if path != root && typeUseSkipDir(e.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !isCSourceName(e.Name()) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		toks := cTokens(string(src))
		// declares[k] lists the names declared by the typedef token k is in.
		declares := map[int][]string{}
		for _, d := range typedefDecls(toks) {
			for k := d.first; k <= d.last; k++ {
				declares[k] = d.names
			}
		}
	next:
		for k, t := range toks {
			if _, want := uses[t.text]; !want {
				continue
			}
			for _, n := range declares[k] {
				if n == t.text {
					continue next
				}
			}
			uses[t.text]++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for s, names := range siteNames {
		used := len(names) > 0
		for _, n := range names {
			if uses[n] == 0 {
				used = false
			}
		}
		out[s] = used
	}
	return out, nil
}
