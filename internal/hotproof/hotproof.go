// Package hotproof holds what L5-cbmc and `tartarus export --release-hotpath`
// must compute identically (CP 6.8): the per-site proof key and the
// API-boundary harness generated from a slice's public prototypes.
package hotproof

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// PropertyFlags are the CBMC property checks L5-cbmc runs on every program;
// they are part of every proof key.
var PropertyFlags = []string{
	"--object-bits", "12",
	"--bounds-check",
	"--pointer-check",
	"--div-by-zero-check",
	"--signed-overflow-check",
	"--unsigned-overflow-check",
	"--pointer-overflow-check",
}

// HarnessName is the file name of the generated API-boundary harness.
const HarnessName = "formal_api_boundary.c"

// Status values of a proof record (proven_asserts[].status).
const (
	StatusProven     = "proven"
	StatusFailed     = "failed"
	StatusNotChecked = "not_checked"
)

// Record is one t_hot_assert site in the L5 report (proven_asserts[]).
type Record = diag.ProvenAssert

type namedFile struct {
	name string
	body []byte
}

func digestFiles(files []namedFile) string {
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%d\x00", f.name, len(f.body))
		h.Write(f.body)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readSet(dir, prefix string, files []string) ([]namedFile, error) {
	var out []namedFile
	seen := map[string]bool{}
	for _, f := range files {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		body, err := os.ReadFile(filepath.Join(dir, filepath.Clean(f)))
		if err != nil {
			return nil, err
		}
		out = append(out, namedFile{prefix + "/" + filepath.ToSlash(f), body})
	}
	return out, nil
}

// Inputs digests the translation units and their dependencies: every source
// and header of the slice and of each resolved dependency (unstaged bytes).
func Inputs(dir string, m *contract.Manifest) (string, error) {
	files, err := readSet(dir, m.Name, append(append([]string{m.Header}, m.AllSources()...), m.GeneratedHeaders()...))
	if err != nil {
		return "", err
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		more, err := readSet(d.Dir, d.Name, append(append([]string{d.Manifest.Header}, d.Manifest.AllSources()...), d.Manifest.GeneratedHeaders()...))
		if err != nil {
			return "", err
		}
		files = append(files, more...)
	}
	return digestFiles(files), nil
}

// Harnesses digests the hand-written formal harnesses and the generated
// API-boundary harness text.
func Harnesses(dir string, m *contract.Manifest, api string) (string, error) {
	// L5 runs the formal harnesses, or the tests when there are none.
	set := m.FormalHarnesses
	if len(set) == 0 {
		set = m.Tests
	}
	files, err := readSet(dir, m.Name, set)
	if err != nil {
		return "", err
	}
	files = append(files, namedFile{m.Name + "/" + HarnessName, []byte(api)})
	return digestFiles(files), nil
}

// Options digests the CBMC configuration: property flags, the compliance
// tier (which selects the language flags) and the unwind bound.
func Options(m *contract.Manifest) string {
	h := sha256.New()
	// The tool version binds the runtime, the CBMC shim and the harness
	// generator the proof ran with.
	fmt.Fprintf(h, "%s\x00%s\x00unwind=%d\x00tartarus=%s", strings.Join(PropertyFlags, " "), m.EffectiveCompliance(), m.EffectiveCBMCUnwind(), version.Number)
	return hex.EncodeToString(h.Sum(nil))
}

// Key is the proof key of one site: any change to the site, its translation
// unit or dependencies, the harnesses or the CBMC options changes it.
func Key(site, inputs, harnesses, options string) string {
	sum := sha256.Sum256([]byte(site + "\x00" + inputs + "\x00" + harnesses + "\x00" + options))
	return hex.EncodeToString(sum[:])
}

// SliceKeyer computes keys for every site of one slice.
type SliceKeyer struct {
	inputs, harnesses, options string
}

// NewKeyer digests a slice once; api is the generated harness text.
func NewKeyer(dir string, m *contract.Manifest, api string) (SliceKeyer, error) {
	in, err := Inputs(dir, m)
	if err != nil {
		return SliceKeyer{}, err
	}
	hs, err := Harnesses(dir, m, api)
	if err != nil {
		return SliceKeyer{}, err
	}
	return SliceKeyer{in, hs, Options(m)}, nil
}

// Key returns the proof key of site.
func (k SliceKeyer) Key(site string) string { return Key(site, k.inputs, k.harnesses, k.options) }

// Prototype is one function declared in a slice's public header.
type Prototype struct {
	Name   string
	Return string
	Params []string // parameter types, empty for (void)
	// Callable reports whether every parameter has a scalar type the
	// generated harness can supply nondeterministically.
	Callable bool
}

var (
	reProto  = regexp.MustCompile(`(?s)([A-Za-z_][A-Za-z0-9_ \t\n*]*?)\b([A-Za-z_][A-Za-z0-9_]*)\s*\(([^()]*)\)\s*;`)
	scalarFn = map[string]string{
		"t_u32":  "t_nondet_u32()",
		"t_u16":  "t_nondet_u16()",
		"t_u8":   "t_nondet_u8()",
		"t_i32":  "(t_i32)t_nondet_u32()",
		"t_i16":  "(t_i16)t_nondet_u16()",
		"t_i8":   "(t_i8)t_nondet_u8()",
		"t_bool": "(t_bool)t_nondet_bool()",
	}
)

// stripComments blanks /* */ comments, keeping offsets.
func stripComments(src string) string {
	b := []byte(src)
	for i := 0; i+1 < len(b); i++ {
		if b[i] == '/' && b[i+1] == '*' {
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
		}
	}
	return string(b)
}

// paramType drops the parameter name from one declaration.
func paramType(p string) string {
	f := strings.Fields(strings.ReplaceAll(p, "*", " * "))
	if len(f) > 1 && f[len(f)-1] != "*" {
		f = f[:len(f)-1]
	}
	return strings.Join(f, " ")
}

// Prototypes parses the function prototypes of a public header.
func Prototypes(header string) []Prototype {
	var out []Prototype
	for _, m := range reProto.FindAllStringSubmatch(stripComments(header), -1) {
		ret := strings.Join(strings.Fields(m[1]), " ")
		if ret == "" || strings.HasPrefix(ret, "#") || strings.Contains(ret, "typedef") || strings.Contains(ret, "return") {
			continue
		}
		p := Prototype{Name: m[2], Return: ret, Callable: true}
		params := strings.TrimSpace(m[3])
		if params != "void" && params != "" {
			for _, raw := range strings.Split(params, ",") {
				typ := paramType(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "const ")))
				p.Params = append(p.Params, typ)
				if _, ok := scalarFn[typ]; !ok {
					p.Callable = false
				}
			}
		} else if params == "" {
			p.Callable = false // old-style declaration: no prototype
		}
		out = append(out, p)
	}
	return out
}

// APIHarness generates the API-boundary harness: one main that calls every
// callable exported function, in header order, with nondeterministic
// scalar arguments. The state each call sees is whatever the earlier calls
// left, so later calls start from nondeterministic state.
func APIHarness(headerFile string, protos []Prototype) string {
	var b strings.Builder
	fmt.Fprintf(&b, "/* Generated by L5-cbmc (CP 6.8 API-boundary harness); never edited. */\n#include \"%s\"\n\nint main(void)\n{\n", filepath.Base(headerFile))
	for _, p := range protos {
		if !p.Callable {
			continue
		}
		args := make([]string, len(p.Params))
		for i, t := range p.Params {
			args[i] = scalarFn[t]
		}
		call := fmt.Sprintf("%s(%s);", p.Name, strings.Join(args, ", "))
		if p.Return != "void" {
			call = "(void)" + call
		}
		b.WriteString("    " + call + "\n")
	}
	b.WriteString("    return 0;\n}\n")
	return b.String()
}

// ForSlice reads the slice header and returns the generated harness and the
// exported prototypes.
func ForSlice(dir string, m *contract.Manifest) (string, []Prototype, error) {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.Clean(m.Header)))
	if err != nil {
		return "", nil, err
	}
	protos := Prototypes(string(raw))
	return APIHarness(m.Header, protos), protos, nil
}

// CallGraph maps each function defined in the sources to the functions of
// the same set it may reach, lexically and failing closed: any mention of a
// slice function in a body is an edge (a call, or its address taken), and a
// function whose name escapes at file scope outside a call shape (a table
// initializer, say) is reachable from every function.
func CallGraph(sources []string) map[string][]string {
	bodies, outside := splitBodies(sources)
	reIdent := regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*\b`)
	var escaped []string
	for _, out := range outside {
		for _, loc := range reIdent.FindAllStringIndex(out, -1) {
			name := out[loc[0]:loc[1]]
			if _, ok := bodies[name]; !ok || slices.Contains(escaped, name) {
				continue
			}
			if !regexp.MustCompile(`^\s*\(`).MatchString(out[loc[1]:]) {
				escaped = append(escaped, name)
			}
		}
	}
	graph := map[string][]string{}
	for name, body := range bodies {
		callees := slices.Clone(escaped)
		for _, id := range reIdent.FindAllString(body, -1) {
			if _, ok := bodies[id]; ok && id != name && !slices.Contains(callees, id) {
				callees = append(callees, id)
			}
		}
		graph[name] = callees
	}
	return graph
}

// splitBodies returns the function bodies by name and the file-scope text
// of each source (bodies removed, comments and preprocessor lines blanked).
func splitBodies(sources []string) (map[string]string, []string) {
	bodies := map[string]string{}
	var outside []string
	reDef := regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*\([^;{}()]*\)\s*\{`)
	rePP := regexp.MustCompile(`(?m)^\s*#.*$`)
	for _, raw := range sources {
		src := rePP.ReplaceAllString(stripComments(raw), "")
		var out strings.Builder
		last := 0
		depth := 0
		for i := 0; i < len(src); i++ {
			switch src[i] {
			case '{':
				if depth == 0 {
					head := src[max(0, i-400) : i+1]
					locs := reDef.FindAllStringSubmatchIndex(head, -1)
					if len(locs) > 0 && locs[len(locs)-1][1] == len(head) {
						loc := locs[len(locs)-1]
						end := matchBrace(src, i)
						bodies[head[loc[2]:loc[3]]] = src[i:end]
						out.WriteString(src[last:i])
						out.WriteString("{}")
						last = end
						i = end - 1
						continue
					}
				}
				depth++
			case '}':
				depth--
			}
		}
		out.WriteString(src[last:])
		outside = append(outside, out.String())
	}
	return bodies, outside
}

// MutableFileState reports the first file-scope object of the sources that
// is not const (module state the generated API harness does not make
// nondeterministic), or "".
func MutableFileState(sources []string) string {
	_, outside := splitBodies(sources)
	reProto := regexp.MustCompile(`^[^=]*\b[A-Za-z_][A-Za-z0-9_]*\s*\(`)
	reTag := regexp.MustCompile(`(?s)^(struct|union|enum)(\s+[A-Za-z_][A-Za-z0-9_]*)?\s*(\{.*\})?$`)
	for _, out := range outside {
		for _, stmt := range splitTopLevel(out) {
			stmt = strings.TrimSpace(strings.ReplaceAll(stmt, "{}", ""))
			if stmt == "" || strings.HasPrefix(stmt, "typedef") || reTag.MatchString(stmt) {
				continue
			}
			if reProto.MatchString(stmt) && !strings.Contains(stmt, "(*") {
				continue
			}
			if strings.Contains(stmt, "const") && (!strings.Contains(stmt, "*") || strings.Contains(stmt, "* const") || strings.Contains(stmt, "*const")) {
				continue
			}
			return strings.Join(strings.Fields(stmt), " ")
		}
	}
	return ""
}

// splitTopLevel cuts file-scope text at semicolons outside braces.
func splitTopLevel(text string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
		case ';':
			if depth == 0 {
				out = append(out, text[last:i])
				last = i + 1
			}
		}
	}
	return out
}

func matchBrace(src string, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(src)
}

// Reaching returns the exported functions (names in exported) whose call
// graph reaches fn, fn itself included when exported.
func Reaching(graph map[string][]string, exported []string, fn string) []string {
	var out []string
	for _, e := range exported {
		seen := map[string]bool{}
		stack := []string{e}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[cur] {
				continue
			}
			seen[cur] = true
			if cur == fn {
				out = append(out, e)
				break
			}
			stack = append(stack, graph[cur]...)
		}
	}
	return out
}

// FileShape is what one C source or header holds at file scope, for the
// CP 7.12a reachability skip, which must only ever err towards running.
type FileShape struct {
	// Functions are the names of the parsed function definitions.
	Functions []string
	// Doubt is non-empty when the text may hide a definition or a call
	// from CallGraph: a brace in a literal, a // comment, a top-level
	// block CallGraph did not take as a function body, or a macro that
	// pastes tokens.
	Doubt string
	// Data is set when the file scope holds anything but function
	// definitions and prototypes (objects, function pointers, types).
	Data bool
	// Macros are the replacement texts of every #define with one.
	Macros []string
}

var (
	reLiteral = regexp.MustCompile(`'(\\.|[^'\\\n])*'|"(\\.|[^"\\\n])*"`)
	reDefine  = regexp.MustCompile(`(?m)^\s*#\s*define\s+[A-Za-z_][A-Za-z0-9_]*(\([^)]*\))?(.*)$`)
)

// Shape reads one source's file scope (see FileShape).
func Shape(source string) FileShape {
	var s FileShape
	text := stripComments(source)
	for _, lit := range reLiteral.FindAllString(text, -1) {
		if strings.ContainsAny(lit, "{}") {
			s.Doubt = "brace in a literal"
		}
	}
	if strings.Contains(reLiteral.ReplaceAllString(text, `""`), "//") {
		s.Doubt = "// comment"
	}
	for _, m := range reDefine.FindAllStringSubmatch(text, -1) {
		if body := strings.TrimSpace(m[2]); body != "" {
			s.Macros = append(s.Macros, body)
			if strings.Contains(body, "##") {
				s.Doubt = "token-pasting macro"
			}
		}
	}
	bodies, outside := splitBodies([]string{source})
	for name := range bodies {
		s.Functions = append(s.Functions, name)
	}
	sort.Strings(s.Functions)
	out := outside[0]
	reProto := regexp.MustCompile(`^[^=]*\b[A-Za-z_][A-Za-z0-9_]*\s*\([^{}]*\)$`)
	isProto := func(piece string) bool {
		return reProto.MatchString(piece) && !strings.Contains(piece, "(*")
	}
	depth, last := 0, 0
	for i := 0; i < len(out); i++ {
		switch out[i] {
		case '{':
			if depth == 0 && strings.HasPrefix(out[i:], "{}") {
				// A parsed function body: its head needs no check.
				last = i + 2
				i++
				continue
			}
			if depth == 0 {
				prev := strings.TrimRight(out[:i], " \t\r\n")
				if prev == "" || strings.HasSuffix(prev, ")") || strings.HasSuffix(prev, ";") || strings.HasSuffix(prev, "}") {
					s.Doubt = "top-level block that is not a parsed function body"
				}
			}
			depth++
		case '}':
			depth--
		case ';':
			if depth == 0 {
				if piece := strings.TrimSpace(out[last:i]); piece != "" && !isProto(piece) {
					s.Data = true
				}
				last = i + 1
			}
		}
	}
	if strings.TrimSpace(out[last:]) != "" {
		s.Data = true
	}
	return s
}
