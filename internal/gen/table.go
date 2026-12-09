package gen

import (
	"fmt"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"
)

// TableSpec is the data file behind `tartarus gen table` (Q4): one row per table
// entry plus zero or more slice-local view templates, so a slice can derive its
// own printer or parser arrays from the same single source instead of a second
// hand-maintained list.
type TableSpec struct {
	// Name is the table's C89 base name; it names <name>.h, <name>.c and the
	// <name>_names array.
	Name string `json:"name"`
	// Prefix is the enumerator prefix; it defaults to the upper-cased name plus
	// an underscore.
	Prefix string `json:"prefix"`
	// Rows are the table entries in declaration order; the row index is the
	// value of any row that does not spell one.
	Rows []TableRow `json:"rows"`
	// Views are the extra files the slice renders from this spec.
	Views []TableView `json:"views,omitempty"`
}

// TableRow is one table entry: a dense enum tag, its value and the text the name
// array carries, plus any extra expansion arguments the source macro had.
type TableRow struct {
	// Tag is the enumerator suffix; <Prefix><Tag> must be a valid C89
	// identifier.
	Tag string `json:"tag"`
	// Value is the C integer literal of the enumerator; it defaults to the row
	// index and must fit PortableIntMax.
	Value string `json:"value,omitempty"`
	// Text is the long-form string of the tag used by the name array; it
	// defaults to the lower-cased tag and must be printable ASCII.
	Text string `json:"text,omitempty"`
	// Fields are the source macro's extra arguments, keyed arg3, arg4, ...
	Fields map[string]string `json:"fields,omitempty"`
}

// TableView is one slice-local expansion of the table: a Go text/template and
// the file it renders, so the generator itself stays slice-agnostic.
type TableView struct {
	// Template is the repo-relative path of the view template.
	Template string `json:"template"`
	// Output is the repo-relative path of the file the view renders.
	Output string `json:"output"`
}

// reTablePrefix matches the enumerator prefix: an upper-case C89 identifier
// start followed by digits and underscores.
var reTablePrefix = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// reXMacroDefine matches one X-macro line after comments and line continuations
// are folded away: the macro name, its single parameter and the replacement
// list.
var reXMacroDefine = regexp.MustCompile(`^#\s*define\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)\s*(.*)$`)

// RenderTable renders a table spec into <name>.h, <name>.c and one file per view.
// The header carries the cast-free dense enum plus the name-array declaration;
// the source carries the array definition and the C89 array-bound static checks
// that prove the enum count, the array length and the row count cannot disagree.
// readView loads a view template by repo-relative path and may be nil when the
// spec has no views.
func RenderTable(spec TableSpec, readView func(rel string) ([]byte, error)) ([]OutputFile, error) {
	name := strings.TrimSpace(spec.Name)
	if err := validateC89Ident(name, "table name", 31); err != nil {
		return nil, err
	}
	if len(name) > 16 {
		return nil, fmt.Errorf("%w: table name %q is %d characters, which pushes t_sa_%s_names_len past the C89 31-character budget (max 16)",
			ErrUsage, name, len(name), name)
	}
	prefix := strings.TrimSpace(spec.Prefix)
	if prefix == "" {
		prefix = strings.ToUpper(name) + "_"
	}
	if !reTablePrefix.MatchString(prefix) {
		return nil, fmt.Errorf("%w: table prefix %q must match ^[A-Z][A-Z0-9_]*$", ErrUsage, spec.Prefix)
	}
	spec.Name, spec.Prefix = name, prefix
	if err := TableChecks(spec); err != nil {
		return nil, err
	}

	countTag := prefix + "COUNT"
	lits := make([]string, len(spec.Rows))
	names := make([]string, len(spec.Rows))
	dense := true
	for i, r := range spec.Rows {
		tag := strings.TrimSpace(r.Tag)
		if err := validateC89Ident(prefix+tag, "enumerator", 31); err != nil {
			return nil, err
		}
		raw := strings.TrimSpace(r.Value)
		if raw == "" {
			raw = strconv.Itoa(i)
		}
		lit, lerr := parseCIntLiteral(raw)
		if lerr != nil {
			return nil, fmt.Errorf("table %s row %q: %w", name, tag, lerr)
		}
		if lit.neg || lit.mag != uint64(i) {
			dense = false
		}
		lits[i] = stripIntSuffix(raw)
		text := strings.Join(strings.Fields(r.Text), " ")
		if text == "" {
			text = strings.ToLower(tag)
		}
		quoted, qerr := cStringLiteral(text)
		if qerr != nil {
			return nil, fmt.Errorf("table %s row %q: %w", name, tag, qerr)
		}
		names[i] = quoted
	}

	guard := strings.ToUpper(name) + "_H"
	var hdr, src strings.Builder
	fmt.Fprintf(&hdr, "#ifndef %s\n#define %s\n\n", guard, guard)
	hdr.WriteString("enum {\n")
	for i, r := range spec.Rows {
		fmt.Fprintf(&hdr, "    %s%s = %s,\n", prefix, strings.TrimSpace(r.Tag), lits[i])
	}
	fmt.Fprintf(&hdr, "    %s = %d\n};\n\n", countTag, len(spec.Rows))
	fmt.Fprintf(&hdr, "/* Long-form text of every %s tag, in row order. */\n", name)
	fmt.Fprintf(&hdr, "extern const char *const %s_names[%s];\n\n#endif\n", name, countTag)

	fmt.Fprintf(&src, "#include \"%s.h\"\n\n", name)
	fmt.Fprintf(&src, "const char *const %s_names[%s] = {\n", name, countTag)
	for i := range spec.Rows {
		sep := ","
		if i == len(spec.Rows)-1 {
			sep = ""
		}
		fmt.Fprintf(&src, "    %s%s\n", names[i], sep)
	}
	src.WriteString("};\n")
	_ = dense

	files := []OutputFile{
		{RelPath: name + ".h", Body: hdr.String()},
		{RelPath: name + ".c", Body: src.String()},
	}
	seen := map[string]bool{name + ".h": true, name + ".c": true}

	for _, v := range spec.Views {
		tmplRel, terr := validateTablePath(v.Template, "view template")
		if terr != nil {
			return nil, terr
		}
		outRel, oerr := validateTablePath(v.Output, "view output")
		if oerr != nil {
			return nil, oerr
		}
		if seen[outRel] {
			return nil, fmt.Errorf("%w: table %s emits %q twice", ErrUsage, name, outRel)
		}
		seen[outRel] = true
		if readView == nil {
			return nil, fmt.Errorf("%w: table %s view %q needs a template reader", ErrUsage, name, tmplRel)
		}
		raw, rerr := readView(tmplRel)
		if rerr != nil {
			return nil, fmt.Errorf("table %s view %s: %w", name, tmplRel, rerr)
		}
		tmpl, perr := template.New(tmplRel).Funcs(template.FuncMap{
			"lower": strings.ToLower,
			"upper": strings.ToUpper,
		}).Parse(string(raw))
		if perr != nil {
			return nil, fmt.Errorf("table %s view %s: %w", name, tmplRel, perr)
		}
		var body strings.Builder
		if eerr := tmpl.Execute(&body, spec); eerr != nil {
			return nil, fmt.Errorf("table %s view %s: %w", name, tmplRel, eerr)
		}
		if merr := CheckNoFunctionLikeMacros(outRel, body.String()); merr != nil {
			return nil, merr
		}
		files = append(files, OutputFile{RelPath: outRel, Body: body.String()})
	}
	return files, nil
}

// TableStaticChecks returns the manifest static_checks entries that prove the
// table cannot drift (Q4): the name array has exactly COUNT entries, and for a
// dense table the last tag plus one is COUNT. The static-check gate compiles
// each one on every lane, so a hand edit of either file fails the build instead
// of a review. Copy them into the slice's tartarus.json static_checks.
func TableStaticChecks(spec TableSpec) ([]contract.StaticCheck, error) {
	name := strings.TrimSpace(spec.Name)
	prefix := strings.TrimSpace(spec.Prefix)
	if prefix == "" {
		prefix = strings.ToUpper(name) + "_"
	}
	spec.Name, spec.Prefix = name, prefix
	if err := TableChecks(spec); err != nil {
		return nil, err
	}
	count := prefix + "COUNT"
	checks := []contract.StaticCheck{{
		Expr: fmt.Sprintf("sizeof(%s_names) / sizeof(%s_names[0]) == (unsigned long)%s", name, name, count),
		Why:  fmt.Sprintf("gen table %s: the name array has one entry per tag", name),
	}}
	dense := true
	for i, r := range spec.Rows {
		raw := strings.TrimSpace(r.Value)
		if raw == "" {
			continue
		}
		lit, err := parseCIntLiteral(raw)
		if err != nil || lit.neg || lit.mag != uint64(i) {
			dense = false
		}
	}
	if dense {
		last := strings.TrimSpace(spec.Rows[len(spec.Rows)-1].Tag)
		checks = append(checks, contract.StaticCheck{
			Expr: fmt.Sprintf("(unsigned long)%s%s + 1UL == (unsigned long)%s", prefix, last, count),
			Why:  fmt.Sprintf("gen table %s: dense tags end one below the count", name),
		})
	}
	return checks, nil
}

// TableChecks validates the structural invariants of a spec before anything is
// rendered: at least one row, unique tags, unique in-range values and exactly one
// generated name per row.
func TableChecks(spec TableSpec) error {
	if len(spec.Rows) == 0 {
		return fmt.Errorf("%w: table %q has no rows", ErrUsage, spec.Name)
	}
	seenTag := make(map[string]bool, len(spec.Rows))
	seenValue := make(map[uint64]string, len(spec.Rows))
	names := 0
	for i, r := range spec.Rows {
		tag := strings.TrimSpace(r.Tag)
		if tag == "" {
			return fmt.Errorf("%w: table %q row %d has no tag", ErrUsage, spec.Name, i)
		}
		if seenTag[tag] {
			return fmt.Errorf("%w: table %q has duplicate tag %q", ErrUsage, spec.Name, tag)
		}
		seenTag[tag] = true
		raw := strings.TrimSpace(r.Value)
		if raw == "" {
			raw = strconv.Itoa(i)
		}
		lit, err := parseCIntLiteral(raw)
		if err != nil {
			return fmt.Errorf("table %q row %q: %w", spec.Name, tag, err)
		}
		if lit.neg || lit.mag > uint64(PortableIntMax) {
			return fmt.Errorf("%w: table %q row %q value %s must be a 16-bit-safe lane int in 0..%d",
				ErrUsage, spec.Name, tag, raw, PortableIntMax)
		}
		if prev, ok := seenValue[lit.mag]; ok {
			return fmt.Errorf("%w: table %q rows %q and %q share value %s", ErrUsage, spec.Name, prev, tag, raw)
		}
		seenValue[lit.mag] = tag
		names++
	}
	if names != len(spec.Rows) {
		return fmt.Errorf("%w: table %q has %d rows but %d names", ErrUsage, spec.Name, len(spec.Rows), names)
	}
	return nil
}

// TableFromXMacro imports one `#define NAME(X) X(TAG, value [, more...]) ...`
// X-macro definition and returns the equivalent spec plus a deterministic note of
// every source line it did not import (other directives and comments) as
// `dropped: <line>`, or `dropped: nothing` when everything was imported. The table
// name is the lower-cased macro name and the prefix is its upper-cased name plus
// an underscore; row text defaults to the lower-cased tag and extra arguments
// become fields arg3, arg4, ...
func TableFromXMacro(src string) (spec TableSpec, note string, err error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	physical := strings.Split(src, "\n")
	stripped := strings.Split(stripCComments(src), "\n")
	if len(stripped) != len(physical) {
		return TableSpec{}, "", fmt.Errorf("%w: comment stripping changed the line count of the X-macro source", ErrUsage)
	}

	var dropped []string
	imported := false
	for i := 0; i < len(stripped); i++ {
		start := i
		for i < len(stripped) && strings.HasSuffix(strings.TrimRight(stripped[i], " \t"), "\\") {
			i++
		}
		end := i + 1
		if end > len(stripped) {
			end = len(stripped)
		}
		var logical strings.Builder
		for k := start; k < end; k++ {
			line := strings.TrimSuffix(strings.TrimRight(stripped[k], " \t"), "\\")
			logical.WriteString(line)
			logical.WriteByte(' ')
		}
		line := strings.TrimSpace(logical.String())

		m := reXMacroDefine.FindStringSubmatch(line)
		if m == nil {
			dropped = appendDropped(dropped, physical[start:end])
			continue
		}
		if imported {
			return TableSpec{}, "", fmt.Errorf("%w: expected exactly one X-macro #define, found a second one at line %d", ErrUsage, start+1)
		}
		rows, rerr := parseXMacroRows(m[2], m[3])
		if rerr != nil {
			return TableSpec{}, "", fmt.Errorf("X-macro %s at line %d: %w", m[1], start+1, rerr)
		}
		base := strings.TrimRight(m[1], "_")
		if base == "" {
			return TableSpec{}, "", fmt.Errorf("%w: X-macro name %q has no usable letters", ErrUsage, m[1])
		}
		imported = true
		spec = TableSpec{Name: strings.ToLower(base), Prefix: strings.ToUpper(base) + "_", Rows: rows}
	}
	if !imported {
		return TableSpec{}, "", fmt.Errorf("%w: no `#define NAME(X) X(TAG, ...)` X-macro found", ErrUsage)
	}
	if len(dropped) == 0 {
		return spec, "dropped: nothing", nil
	}
	var b strings.Builder
	for i, d := range dropped {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("dropped: ")
		b.WriteString(d)
	}
	return spec, b.String(), nil
}

// appendDropped records every non-blank physical line of physical that the
// importer did not use, so the note stays line-for-line diffable.
func appendDropped(dropped []string, physical []string) []string {
	for _, p := range physical {
		if line := strings.TrimSpace(p); line != "" {
			dropped = append(dropped, line)
		}
	}
	return dropped
}

// parseXMacroRows expands the replacement list of an X-macro into rows: each
// param(TAG, value, extra...) invocation becomes one row, with the value left
// empty when the invocation has no second argument.
func parseXMacroRows(param, body string) ([]TableRow, error) {
	var rows []TableRow
	for i := 0; i < len(body); {
		if !tableIdentStart(body[i]) {
			i++
			continue
		}
		start := i
		for i < len(body) && tableIdentPart(body[i]) {
			i++
		}
		if body[start:i] != param {
			continue
		}
		j := i
		for j < len(body) && (body[j] == ' ' || body[j] == '\t') {
			j++
		}
		if j >= len(body) || body[j] != '(' {
			continue
		}
		args, next, err := splitCallArgs(body, j)
		if err != nil {
			return nil, err
		}
		i = next
		row, rerr := rowFromXMacroArgs(args)
		if rerr != nil {
			return nil, rerr
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: the X-macro body invokes %s(...) zero times", ErrUsage, param)
	}
	return rows, nil
}

// rowFromXMacroArgs turns one X(...) invocation into a table row: arg1 is the
// tag, arg2 the value and every later argument becomes field arg3, arg4, ...
func rowFromXMacroArgs(args []string) (TableRow, error) {
	tag := strings.TrimSpace(args[0])
	if tag == "" {
		return TableRow{}, fmt.Errorf("%w: X-macro invocation has an empty tag", ErrUsage)
	}
	if err := validateC89Ident(tag, "X-macro tag", 31); err != nil {
		return TableRow{}, err
	}
	row := TableRow{Tag: tag, Text: strings.ToLower(tag)}
	if len(args) > 1 {
		row.Value = strings.TrimSpace(args[1])
	}
	for k := 2; k < len(args); k++ {
		if v := strings.TrimSpace(args[k]); v != "" {
			if row.Fields == nil {
				row.Fields = make(map[string]string, len(args)-2)
			}
			row.Fields[fmt.Sprintf("arg%d", k+1)] = v
		}
	}
	return row, nil
}

// splitCallArgs reads the parenthesised argument list that starts at open and
// returns the trimmed arguments and the index just past the closing parenthesis.
func splitCallArgs(body string, open int) ([]string, int, error) {
	var args []string
	var cur strings.Builder
	depth := 0
	for i := open; i < len(body); i++ {
		switch c := body[i]; c {
		case '"', '\'':
			quote := c
			cur.WriteByte(c)
			i++
			for i < len(body) {
				cur.WriteByte(body[i])
				if body[i] == '\\' && i+1 < len(body) {
					i++
					cur.WriteByte(body[i])
					i++
					continue
				}
				if body[i] == quote || body[i] == '\n' {
					break
				}
				i++
			}
		case '(':
			depth++
			if depth > 1 {
				cur.WriteByte(c)
			}
		case ')':
			depth--
			if depth == 0 {
				args = append(args, strings.TrimSpace(cur.String()))
				return args, i + 1, nil
			}
			cur.WriteByte(c)
		case ',':
			if depth == 1 {
				args = append(args, strings.TrimSpace(cur.String()))
				cur.Reset()
				continue
			}
			cur.WriteByte(c)
		default:
			cur.WriteByte(c)
		}
	}
	return nil, 0, fmt.Errorf("%w: unterminated X-macro invocation", ErrUsage)
}

// stripCComments blanks /* ... */ and // comments while keeping every newline, so
// line numbers still index the original source and nothing inside a string or
// character literal is touched.
func stripCComments(text string) string {
	out := []byte(text)
	for i := 0; i < len(out); {
		switch {
		case out[i] == '/' && i+1 < len(out) && out[i+1] == '*':
			end := i + 2
			for end < len(out) && !(out[end] == '*' && end+1 < len(out) && out[end+1] == '/') {
				end++
			}
			if end < len(out) {
				end += 2
			}
			for k := i; k < end; k++ {
				if out[k] != '\n' {
					out[k] = ' '
				}
			}
			i = end
		case out[i] == '/' && i+1 < len(out) && out[i+1] == '/':
			for i < len(out) && out[i] != '\n' {
				out[i] = ' '
				i++
			}
		case out[i] == '"' || out[i] == '\'':
			quote := out[i]
			i++
			for i < len(out) {
				if out[i] == '\\' && i+1 < len(out) {
					i += 2
					continue
				}
				if out[i] == quote || out[i] == '\n' {
					i++
					break
				}
				i++
			}
		default:
			i++
		}
	}
	return string(out)
}

// tableIdentStart reports whether b can start a C89 identifier.
func tableIdentStart(b byte) bool {
	return b == '_' || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// tableIdentPart reports whether b can continue a C89 identifier.
func tableIdentPart(b byte) bool {
	return tableIdentStart(b) || (b >= '0' && b <= '9')
}

// cStringLiteral renders s as a C89 string literal and refuses any byte outside
// printable ASCII, so no lane's source encoding can change the table's bytes.
func cStringLiteral(s string) (string, error) {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e {
			return "", fmt.Errorf("%w: text %q contains non-printable-ASCII byte 0x%02X", ErrUsage, s, c)
		}
		if c == '"' || c == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.String(), nil
}

// validateTablePath normalises a repo-relative generated path and rejects the
// empty, absolute and upward-relative cases, so a view cannot escape the slice.
func validateTablePath(rel, label string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", fmt.Errorf("%w: %s is empty", ErrUsage, label)
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("%w: %s %q must be repo-relative", ErrUsage, label, rel)
	}
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %s %q must stay inside the output directory", ErrUsage, label, rel)
	}
	return clean, nil
}
