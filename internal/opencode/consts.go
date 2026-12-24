package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
)

// Per-lane literal substitution (CP 5.12a, GM obj-constants Q2/Q5). Tier 0
// keeps wide or unsigned constants as typed objects ('extern const t_u32 K;'
// plus a .c definition, or a block/file 'static const'). Open Watcom loads
// such an object from memory, so each lane's private copy of a slice replaces
// every use with the literal the object was initialised with, cast to the
// object's type. The locked tree is never edited.

// ConstDef is a const integer object with static storage and a literal
// initializer, as tartarus-lint --opencode-consts reports it. ID is the place
// of its name in the file; it tells the constants of two blocks apart. An
// external object that cannot be folded has an empty Literal.
type ConstDef struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Literal  string `json:"literal"`
	Internal bool   `json:"internal"`
	ID       int    `json:"id"`
	Begin    int    `json:"begin"`
	End      int    `json:"end"`
}

// ConstUse is one reference to a const integer object with static storage.
// Def is the ID of the internal definition it refers to, -1 for an external
// one. Macro is set when the reference comes from a macro expansion, which the
// substitution cannot edit, and Addr when it only takes the address.
type ConstUse struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Internal bool   `json:"internal"`
	Def      int    `json:"def"`
	Macro    bool   `json:"macro"`
	Addr     bool   `json:"addr"`
	Begin    int    `json:"begin"`
	End      int    `json:"end"`
}

// ConstReport is the parser's view of one file.
type ConstReport struct {
	Defs []ConstDef `json:"defs"`
	Uses []ConstUse `json:"uses"`
}

// ConstFile is one source file of a staged build: Key is unique across the
// build (tree index plus relative path), Body its current bytes.
type ConstFile struct {
	Key    string
	Body   []byte
	Report *ConstReport
}

// constObjectDef matches the start of an initialised const object of an integer
// type or a typedef ("const t_q15 K =", "static const unsigned long K ="): the
// cheap pre-filter before the parser runs. A miss leaves the constant in
// memory, and TestConstantsCostNothingE2E names it.
var constObjectDef = regexp.MustCompile(`\bconst\s+(t_\w+|unsigned|signed|int|long|short|char)\b[^;(){}]*=`)

// MayContainConstObjects reports whether a file may define a foldable typed
// constant (CP 5.12a).
func MayContainConstObjects(source []byte) bool {
	return constObjectDef.Match(source)
}

// ScanConstFiles runs tartarus-lint --opencode-consts once over paths with
// the given clang flags; each def and use names its main file.
func ScanConstFiles(ctx context.Context, paths []string, flags []string) (*ConstReport, error) {
	out, stderr, err := linttool.Output(ctx, []string{"--opencode-consts"}, paths, flags)
	if err != nil {
		return nil, lintError(fmt.Sprintf("scan typed constants in %v", paths), err, stderr)
	}
	var report ConstReport
	if err := json.Unmarshal(out, &report); err != nil {
		return nil, fmt.Errorf("read typed constants of %v: %w", paths, err)
	}
	return &report, nil
}

// Split returns the part of a multi-file report whose main file is path.
func (r *ConstReport) Split(path string) *ConstReport {
	out := &ConstReport{}
	for _, d := range r.Defs {
		if d.File == path {
			out.Defs = append(out.Defs, d)
		}
	}
	for _, u := range r.Uses {
		if u.File == path {
			out.Uses = append(out.Uses, u)
		}
	}
	return out
}

// plainCast matches a number under one cast, "((t_u32)0xFFFFFFFFUL)".
var plainCast = regexp.MustCompile(`^\(\((\w+)\)[0-9][0-9A-Za-z]*\)$`)

// foldedText is the text a use gets: the literal under a cast to the constant's
// type. A literal that already is a number under that cast stands as it is; a
// larger expression needs the cast, because its own type may be wider.
func foldedText(def *ConstDef) string {
	if m := plainCast.FindStringSubmatch(def.Literal); m != nil && m[1] == def.Type {
		return def.Literal
	}
	return "((" + def.Type + ")" + def.Literal + ")"
}

// maxColumns is the line limit of T-L1-LINE-LEN, which an export also keeps.
const maxColumns = 100

// WrapLongLines breaks each line over the limit at a space, the continuation
// four columns deeper: at the outermost parentheses in the line's last 40
// columns, or else at the last space that fits. An export ships this text. A
// build that a gate runs must not wrap, because every later line would move. A
// space in a literal or a preprocessor directive never breaks; a line without
// another one stays as it is.
func WrapLongLines(body []byte) []byte {
	kind := textKinds(body)
	out := make([]byte, 0, len(body)+64)
	for start := 0; start < len(body); {
		end := len(body)
		if n := bytes.IndexByte(body[start:], '\n'); n >= 0 {
			end = start + n + 1
		}
		indent := start
		for indent < end && (body[indent] == ' ' || body[indent] == '\t') {
			indent++
		}
		pre, from := body[start:indent], indent // the columns before from are pre
		for {
			at := breakAt(body[from:end], kind[from:end], len(pre))
			if at < 0 {
				break
			}
			out = append(append(append(out, pre...), body[from:from+at]...), '\n')
			from += at + 1
			pre = append(slices.Clone(body[start:indent]), "    "...)
		}
		out = append(append(out, pre...), body[from:end]...)
		start = end
	}
	return out
}

// breakAt returns the index of the space where text, which starts after used
// columns, breaks, or -1 when it fits or has no such space.
func breakAt(text []byte, kind []textKind, used int) int {
	if used+len(bytes.TrimRight(text, "\r\n")) <= maxColumns {
		return -1
	}
	last, best, bestDepth, depth := -1, -1, 0, 0
	for i := 0; i < len(text) && used+i <= maxColumns; i++ {
		switch {
		case kind[i] == textFixed:
		case text[i] == ' ' && i > 0:
			last = i
			if used+i >= maxColumns-40 && (best < 0 || depth <= bestDepth) {
				best, bestDepth = i, depth
			}
		case kind[i] == textCode && text[i] == '(':
			depth++
		case kind[i] == textCode && text[i] == ')':
			depth--
		}
	}
	if best >= 0 {
		return best
	}
	return last
}

// textKind says what a byte of a C file belongs to.
type textKind byte

const (
	textCode    textKind = iota
	textComment          // white space may change here
	textFixed            // a literal or a preprocessor directive
)

// textKinds gives the kind of each byte of a C89 file. It does not know
// trigraphs, nor a comment sign that a spliced line cuts in two. A literal that
// is broken for that reason does not compile, and an export is compiled.
func textKinds(body []byte) []textKind {
	kind := make([]textKind, len(body))
	var quote byte
	comment, directive, blank := false, false, true // blank: only white space on this line so far
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case comment:
			kind[i] = textComment
			if c == '/' && body[i-1] == '*' {
				comment = false
			}
		case quote != 0:
			kind[i] = textFixed
			if c == '\\' && i+1 < len(body) {
				if body[i+1] == '\r' && i+2 < len(body) { // a line spliced with CR LF
					i++
					kind[i] = textFixed
				}
				i++
				kind[i] = textFixed
			} else if c == quote || c == '\n' {
				quote = 0
			}
		case c == '/' && i+2 < len(body) && body[i+1] == '*':
			kind[i], kind[i+1] = textComment, textComment
			i++
			comment = true
			if body[i+1] == '/' { // the text "/*/" does not close
				i++
				kind[i] = textComment
			}
		case c == '"' || c == '\'':
			quote = c
			kind[i] = textFixed
		case c == '#' && blank:
			directive = true
		}
		if directive {
			kind[i] = textFixed
		}
		if c == '\n' && !comment {
			spliced := i > 0 && (body[i-1] == '\\' || (body[i-1] == '\r' && i > 1 && body[i-2] == '\\'))
			directive = directive && spliced
			blank = true
		} else if c != ' ' && c != '\t' && !comment && kind[i] != textComment {
			blank = false
		}
	}
	return kind
}

var (
	asmGlobal = regexp.MustCompile(`\.(?:globl|global|weak)\s+([^;\n]*)`)
	asmName   = regexp.MustCompile(`^\s*"?([A-Za-z_.$][\w.$]*)`)
	includesC = regexp.MustCompile(`(?m)^\s*#\s*include\s*[<"][^>"\n]+\.c[>"]`)
)

// IncludesSource reports whether a file includes a .c file, which may define
// an external constant that the file itself never names.
func IncludesSource(source []byte) bool { return includesC.Match(source) }

// AsmGlobals returns the names that an assembly file exports to C.
func AsmGlobals(source []byte) []string {
	var names []string
	for _, m := range asmGlobal.FindAllSubmatch(source, -1) {
		for _, item := range strings.Split(string(m[1]), ",") {
			if name := asmName.FindStringSubmatch(item); name != nil {
				names = append(names, name[1])
			}
		}
	}
	return names
}

// AsmReport reports the exported names of an assembly file as definitions
// that cannot be folded.
func AsmReport(source []byte) *ConstReport {
	out := &ConstReport{}
	for _, name := range AsmGlobals(source) {
		out.Defs = append(out.Defs, ConstDef{Name: name})
	}
	return out
}

// FoldConstants returns the files whose bytes change when every foldable use
// is replaced by "((<type>)<literal>)" (foldedText). An internal definition
// whose uses were all replaced is blanked (newlines kept, so line numbers and
// assertion site ordinals do not move); an external definition stays, since
// another translation unit may still link to it, and so does one whose address
// is taken. An external name is folded only when every definition of it in the
// build has one value, and the use declares it with the definition's type.
func FoldConstants(files []ConstFile) (map[string][]byte, error) {
	type internalKey struct {
		file string
		id   int
	}
	external := make(map[string]*ConstDef)
	conflict := make(map[string]bool)
	internal := make(map[internalKey]*ConstDef)
	for _, f := range files {
		if f.Report == nil {
			continue
		}
		for i := range f.Report.Defs {
			d := &f.Report.Defs[i]
			if d.Literal == "" {
				conflict[d.Name] = true
				continue
			}
			if d.Begin < 0 || d.End > len(f.Body) || d.End <= d.Begin {
				return nil, fmt.Errorf("invalid constant definition range for %s in %s", d.Name, f.Key)
			}
			if d.Internal {
				internal[internalKey{f.Key, d.ID}] = d
				continue
			}
			if prev, ok := external[d.Name]; ok && (prev.Literal != d.Literal || prev.Type != d.Type) {
				conflict[d.Name] = true
			}
			external[d.Name] = d
		}
	}
	resolve := func(key string, u ConstUse) *ConstDef {
		def := external[u.Name]
		if u.Internal {
			def = internal[internalKey{key, u.Def}]
		} else if conflict[u.Name] {
			return nil
		}
		if def == nil || def.Name != u.Name || def.Type != u.Type {
			return nil
		}
		return def
	}

	out := make(map[string][]byte)
	for _, f := range files {
		if f.Report == nil {
			continue
		}
		type span struct {
			begin, end int
			text       []byte
		}
		var spans []span
		kept := make(map[int]bool) // internal definitions with a use left unfolded
		for _, u := range f.Report.Uses {
			def := resolve(f.Key, u)
			if def == nil || u.Macro || u.Addr {
				kept[u.Def] = true
				continue
			}
			if u.Begin < 0 || u.End > len(f.Body) || u.End <= u.Begin || string(f.Body[u.Begin:u.End]) != u.Name {
				return nil, fmt.Errorf("invalid use range for %s in %s", u.Name, f.Key)
			}
			spans = append(spans, span{u.Begin, u.End, []byte(foldedText(def))})
		}
		for _, d := range f.Report.Defs {
			if !d.Internal || kept[d.ID] {
				continue
			}
			blank := slices.Clone(f.Body[d.Begin:d.End])
			for i, c := range blank {
				if c != '\n' {
					blank[i] = ' '
				}
			}
			spans = append(spans, span{d.Begin, d.End, blank})
		}
		if len(spans) == 0 {
			continue
		}
		slices.SortFunc(spans, func(a, b span) int { return a.begin - b.begin })
		var buf bytes.Buffer
		offset := 0
		for _, s := range spans {
			if s.begin < offset {
				return nil, fmt.Errorf("overlapping constant substitutions in %s", f.Key)
			}
			buf.Write(f.Body[offset:s.begin])
			buf.Write(s.text)
			offset = s.end
		}
		buf.Write(f.Body[offset:])
		if !bytes.Equal(buf.Bytes(), f.Body) {
			out[f.Key] = buf.Bytes()
		}
	}
	return out, nil
}
