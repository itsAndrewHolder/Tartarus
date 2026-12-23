package export

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
)

// InlineMarker annotates a Tier 0 function definition that `tartarus export
// --std c99` emits as a static inline definition in the generated header and
// that every generated <slice>.hpp carries inline (CP 5.11). The source stays
// plain C89: the marker is a comment, never a preprocessor switch.
const InlineMarker = "/* @tartarus-inline */"

// RestrictMarker annotates a parameter that CP 6.7's opt-in --restrict export
// qualifies with restrict. The AST hook reports the annotated parameters;
// plain --std c99 never emits restrict (Rule 8.14), so it stays Tier 0 clean.
const RestrictMarker = "/* @tartarus-restrict */"

// InlineFunc is one @tartarus-inline function definition found by the clang
// AST scan of a slice source.
type InlineFunc struct {
	Slice string `json:"slice"`
	File  string `json:"file"`
	Name  string `json:"name"`
	// Text is the exact definition, from its return type through the closing brace.
	Text string `json:"text"`
	// Signature is the declarator text before the body, without the brace.
	Signature string `json:"signature"`
	// Callees lists every function the body refers to by name.
	Callees []string `json:"callees,omitempty"`
	// RestrictParams names parameters annotated with RestrictMarker (CP 6.7 hook).
	RestrictParams []string `json:"restrict_params,omitempty"`
}

// HasInlineMarker reports whether src annotates any definition for inlining.
func HasInlineMarker(src []byte) bool {
	return bytes.Contains(src, []byte(InlineMarker))
}

type astLoc struct {
	Offset       *int    `json:"offset"`
	File         string  `json:"file"`
	TokLen       int     `json:"tokLen"`
	IncludedFrom *astRef `json:"includedFrom"`
	SpellingLoc  *astLoc `json:"spellingLoc"`
	ExpansionLoc *astLoc `json:"expansionLoc"`
}

type astRef struct {
	File string `json:"file"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type astNode struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	IsImplicit   bool   `json:"isImplicit"`
	StorageClass string `json:"storageClass"`
	Loc          astLoc `json:"loc"`
	Range        struct {
		Begin astLoc `json:"begin"`
		End   astLoc `json:"end"`
	} `json:"range"`
	ReferencedDecl *astRef   `json:"referencedDecl"`
	Inner          []astNode `json:"inner"`
}

// astFiles walks the dump in print order. Clang's JSON dump writes a
// location's "file" only when it differs from the previous location printed,
// so the file of every node is recovered by replaying that order.
type astFiles struct {
	cur   string
	files map[*astNode]string
}

func (w *astFiles) loc(l *astLoc) {
	if l == nil {
		return
	}
	if l.SpellingLoc != nil || l.ExpansionLoc != nil {
		w.loc(l.SpellingLoc)
		w.loc(l.ExpansionLoc)
		return
	}
	if l.File != "" {
		w.cur = l.File
	}
}

func (w *astFiles) walk(n *astNode) {
	w.loc(&n.Loc)
	w.files[n] = w.cur
	w.loc(&n.Range.Begin)
	w.loc(&n.Range.End)
	for i := range n.Inner {
		w.walk(&n.Inner[i])
	}
}

func plainOffset(l astLoc) (int, int, bool) {
	if l.SpellingLoc != nil || l.ExpansionLoc != nil || l.Offset == nil {
		return 0, 0, false
	}
	return *l.Offset, l.TokLen, true
}

func collectCallees(n *astNode, seen map[string]bool, out *[]string) {
	if n.Kind == "DeclRefExpr" && n.ReferencedDecl != nil && n.ReferencedDecl.Kind == "FunctionDecl" {
		if !seen[n.ReferencedDecl.Name] {
			seen[n.ReferencedDecl.Name] = true
			*out = append(*out, n.ReferencedDecl.Name)
		}
	}
	for i := range n.Inner {
		collectCallees(&n.Inner[i], seen, out)
	}
}

func collectRestrict(src []byte, fn *astNode) []string {
	var out []string
	for i := range fn.Inner {
		p := &fn.Inner[i]
		if p.Kind != "ParmVarDecl" {
			continue
		}
		begin, _, ok := plainOffset(p.Range.Begin)
		end, tok, ok2 := plainOffset(p.Range.End)
		if !ok || !ok2 || end+tok > len(src) || begin > end {
			continue
		}
		marked := bytes.Contains(src[begin:end+tok], []byte(RestrictMarker))
		for _, c := range precedingComments(src, begin) {
			if c == RestrictMarker {
				marked = true
			}
		}
		if marked {
			out = append(out, p.Name)
		}
	}
	return out
}

// precedingComments returns the comments that directly precede offset, nearest
// first, separated from it and from each other only by whitespace.
func precedingComments(src []byte, offset int) []string {
	var out []string
	i := offset
	for {
		for i > 0 && (src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\n' || src[i-1] == '\r') {
			i--
		}
		if i < 2 || src[i-1] != '/' || src[i-2] != '*' {
			return out
		}
		start := bytes.LastIndex(src[:i-2], []byte("/*"))
		if start < 0 {
			return out
		}
		out = append(out, string(src[start:i]))
		i = start
	}
}

// ParseInlineAST finds the @tartarus-inline function definitions of one
// source from its clang JSON AST dump (-Xclang -ast-dump=json -fsyntax-only).
// mainFile is the path the dump names for the source; src is its text.
func ParseInlineAST(dump []byte, mainFile string, src []byte, slice, rel string) ([]InlineFunc, error) {
	var root astNode
	if err := json.Unmarshal(dump, &root); err != nil {
		return nil, fmt.Errorf("parse clang AST dump of %s: %w", rel, err)
	}
	w := &astFiles{files: map[*astNode]string{}}
	w.walk(&root)
	var out []InlineFunc
	bound := 0
	for i := range root.Inner {
		fn := &root.Inner[i]
		if fn.Kind != "FunctionDecl" || fn.IsImplicit || w.files[fn] != mainFile {
			continue
		}
		var body *astNode
		for j := range fn.Inner {
			if fn.Inner[j].Kind == "CompoundStmt" {
				body = &fn.Inner[j]
			}
		}
		if body == nil {
			continue
		}
		begin, _, ok := plainOffset(fn.Range.Begin)
		end, tok, ok2 := plainOffset(fn.Range.End)
		bodyBegin, _, ok3 := plainOffset(body.Range.Begin)
		if !ok || !ok2 || !ok3 || begin > bodyBegin || end+tok > len(src) {
			continue
		}
		marked := false
		for _, c := range precedingComments(src, begin) {
			if c == InlineMarker {
				marked = true
			}
		}
		if !marked {
			continue
		}
		bound++
		if fn.StorageClass != "" {
			return nil, fmt.Errorf("%s: @tartarus-inline function %s must have external linkage (storage class %q)", rel, fn.Name, fn.StorageClass)
		}
		f := InlineFunc{
			Slice:          slice,
			File:           rel,
			Name:           fn.Name,
			Text:           string(src[begin : end+tok]),
			Signature:      strings.TrimSpace(string(src[begin:bodyBegin])),
			RestrictParams: collectRestrict(src, fn),
		}
		seen := map[string]bool{fn.Name: true}
		collectCallees(body, seen, &f.Callees)
		out = append(out, f)
	}
	if want := bytes.Count(src, []byte(InlineMarker)); want != bound {
		return nil, fmt.Errorf("%s: %d %s marker(s) but %d bound to a function definition: the marker must directly precede a definition", rel, want, InlineMarker, bound)
	}
	return out, nil
}

// ScanInlineAST runs the clang AST dump over each source of one slice and
// returns its @tartarus-inline definitions. It runs inside the Tartarus image
// (tartarus-runner inline-scan), with the compiler and flags of the lane registry.
func ScanInlineAST(ctx context.Context, clang string, args []string, slice, dir string, sources []string) ([]InlineFunc, error) {
	var out []InlineFunc
	for _, rel := range sources {
		path := filepath.Join(dir, filepath.Clean(rel))
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if !HasInlineMarker(src) {
			continue
		}
		cmdArgs := append(append([]string{"-Xclang", "-ast-dump=json", "-fsyntax-only"}, args...), path)
		cmd := exec.CommandContext(ctx, clang, cmdArgs...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("%s AST dump of %s: %v: %s", clang, rel, err, strings.TrimSpace(stderr.String()))
		}
		funcs, err := ParseInlineAST(stdout.Bytes(), path, src, slice, rel)
		if err != nil {
			return nil, err
		}
		out = append(out, funcs...)
	}
	return out, nil
}

// OrderInline sorts inline definitions so that every callee precedes its
// callers (dependency order), keeping source order otherwise.
func OrderInline(funcs []InlineFunc) ([]InlineFunc, error) {
	idx := make(map[string]int, len(funcs))
	for i, f := range funcs {
		if prev, ok := idx[f.Name]; ok {
			return nil, fmt.Errorf("duplicate @tartarus-inline definition of %s in %s and %s",
				f.Name, funcs[prev].File, f.File)
		}
		idx[f.Name] = i
	}
	state := make([]int, len(funcs)) // 0 new, 1 visiting, 2 done
	var out []InlineFunc
	var visit func(i int) error
	visit = func(i int) error {
		switch state[i] {
		case 1:
			return fmt.Errorf("@tartarus-inline functions call each other in a cycle through %s", funcs[i].Name)
		case 2:
			return nil
		}
		state[i] = 1
		callees := append([]string(nil), funcs[i].Callees...)
		sort.SliceStable(callees, func(a, b int) bool { return idx[callees[a]] < idx[callees[b]] })
		for _, c := range callees {
			if j, ok := idx[c]; ok {
				if err := visit(j); err != nil {
					return err
				}
			}
		}
		state[i] = 2
		out = append(out, funcs[i])
		return nil
	}
	for i := range funcs {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SandboxInlineScan runs the runner's inline-scan subcommand in the image.
func SandboxInlineScan(ctx context.Context, image, dir string, mounts []docker.DepMount, depFlags []string) ([]InlineFunc, error) {
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, append([]string{"inline-scan"}, depFlags...)...)
	if err != nil {
		return nil, err
	}
	var funcs []InlineFunc
	if err := json.Unmarshal(raw, &funcs); err != nil {
		return nil, fmt.Errorf("parse inline-scan output: %w", err)
	}
	return funcs, nil
}

// SandboxCheck runs the runner's export-check subcommand on a staged export.
func SandboxCheck(ctx context.Context, image, dir string) (diag.Report, error) {
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, "",
		[]docker.DepMount{{Name: "export", HostDir: dir, Target: exportcheck.MountDir}}, "export-check")
	if err != nil {
		return diag.Report{}, err
	}
	var rep diag.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return diag.Report{}, fmt.Errorf("parse export-check output: %w", err)
	}
	return rep, nil
}

// inlineDefinitions renders funcs as static inline definitions.
func inlineDefinitions(funcs []InlineFunc) string {
	var b strings.Builder
	for _, f := range funcs {
		b.WriteString("static inline ")
		b.WriteString(f.Text)
		b.WriteString("\n\n")
	}
	return b.String()
}

// inlinePrototypes renders funcs as external C89 prototypes.
func inlinePrototypes(funcs []InlineFunc) string {
	var b strings.Builder
	for _, f := range funcs {
		b.WriteString(f.Signature)
		b.WriteString(";\n\n")
	}
	return b.String()
}

// removeInlineDefinitions cuts each definition (and the marker comments
// directly above it) out of code, for the --std c99 .c file.
func removeInlineDefinitions(code string, funcs []InlineFunc) (string, error) {
	for _, f := range funcs {
		at := -1
		lexed := blankCode(code)
		for offset := 0; f.Text != ""; {
			match := strings.Index(code[offset:], f.Text)
			if match < 0 {
				break
			}
			pos := offset + match
			offset = pos + 1
			if lexed[pos] != code[pos] {
				continue // example text inside a comment or literal
			}
			if at >= 0 {
				return "", fmt.Errorf("multiple verbatim definitions of @tartarus-inline function %s", f.Name)
			}
			at = pos
		}
		if at < 0 {
			return "", fmt.Errorf("@tartarus-inline definition of %s not found verbatim in the exported source", f.Name)
		}
		start := at
		for _, c := range precedingComments([]byte(code), at) {
			if c != InlineMarker && c != "/* @tartarus-hot */" {
				break
			}
			start = strings.LastIndex(code[:start], c)
		}
		code = code[:start] + code[at+len(f.Text):]
	}
	return code, nil
}

// CppConsumerHeader renders the export-generated <slice>.hpp: the only place
// extern "C" linkage lives for a C slice (CP 5.11). prelude goes inside the
// extern "C" block ahead of the #include (type sections and static inline
// definitions for a C89 header); systemIncludes go before the block.
func CppConsumerHeader(banner, sliceName, headerFile, cHeaderGuard string, systemIncludes []string, prelude string) string {
	guard := "TARTARUS_EXPORT_" + strings.ToUpper(sanitizeGuardIdent(sliceName)) + "_HPP"
	safeHdr := strings.NewReplacer(`"`, "", `\`, "/", "\r", "", "\n", "").Replace(headerFile)
	var b strings.Builder
	b.WriteString(banner)
	fmt.Fprintf(&b, "/* C++ consumer header for C slice %s, generated by tartarus export.\n", sliceName)
	b.WriteString(" * Include it directly from C++; it owns the extern \"C\" linkage.\n")
	fmt.Fprintf(&b, " * Include this .hpp before anything that includes %s. */\n", safeHdr)
	fmt.Fprintf(&b, "#ifndef %s\n#define %s\n\n", guard, guard)
	if cHeaderGuard != "" {
		fmt.Fprintf(&b, "#ifdef %s\n#error \"Include %s.hpp before anything that includes %s\"\n#endif\n\n",
			cHeaderGuard, sliceName, safeHdr)
	}
	for _, inc := range systemIncludes {
		fmt.Fprintf(&b, "#include <%s>\n", inc)
	}
	if len(systemIncludes) > 0 {
		b.WriteByte('\n')
	}
	b.WriteString("extern \"C\" {\n\n")
	if prelude != "" {
		b.WriteString(prelude)
		if !strings.HasSuffix(prelude, "\n\n") {
			b.WriteByte('\n')
		}
	}
	fmt.Fprintf(&b, "#include \"%s\"\n\n", safeHdr)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "#endif /* %s */\n", guard)
	return b.String()
}

var errNoInlineScan = errors.New("the @tartarus-inline AST scan requires a Tartarus build sandbox")

// scanInline runs the sandbox AST scan when the slice or a dependency
// annotates a definition with InlineMarker; otherwise it costs nothing.
func (opts Options) scanInline(m *contract.Manifest, deps []contract.ResolvedDep) ([]InlineFunc, error) {
	slices := append([]contract.ResolvedDep{{Name: m.Name, Dir: opts.SliceDir, Manifest: m}}, deps...)
	for _, slice := range slices {
		for _, file := range slice.Manifest.SourcesForLane(opts.Lane) {
			body, err := os.ReadFile(filepath.Join(slice.Dir, file))
			if err != nil {
				return nil, err
			}
			if HasInlineMarker(body) {
				if opts.InlineScan == nil {
					return nil, errNoInlineScan
				}
				return opts.InlineScan()
			}
		}
	}
	return nil, nil
}

// removeProtoBlocks drops the prototype blocks (doc comment plus
// declaration, separated by blank lines) that declare one of names.
func removeProtoBlocks(section string, names map[string]bool) string {
	if len(names) == 0 || section == "" {
		return section
	}
	blocks := strings.Split(section, "\n\n")
	kept := blocks[:0]
	for _, blk := range blocks {
		code := blankCode(blk)
		drop := false
		if m := reFuncProtoName.FindStringSubmatch(code); m != nil && names[m[1]] {
			drop = true
		}
		if !drop {
			kept = append(kept, blk)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n\n"))
}
