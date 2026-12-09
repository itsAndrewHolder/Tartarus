package gen

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// reTableEnumRow matches one emitted `gen table` enumerator line.
var reTableEnumRow = regexp.MustCompile(`(?m)^    ([A-Z][A-Z0-9_]*) = ([0-9A-Za-z]+),?$`)

// reEnumBlock matches one emitted anonymous enum block.
var reEnumBlock = regexp.MustCompile(`(?s)enum \{[^{}]*\}`)

// reCString matches one C string literal body.
var reCString = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// opTableSpec is the small explicit-value table the table subtests render.
func opTableSpec() TableSpec {
	return TableSpec{
		Name:   "t_op",
		Prefix: "T_OP_",
		Rows: []TableRow{
			{Tag: "ADD", Value: "0x01", Text: "add"},
			{Tag: "SUB", Value: "0x02", Text: "sub"},
			{Tag: "MUL", Value: "0x03", Text: "mul"},
		},
	}
}

// objTableEnum parses the enumerators of an emitted table header into a name to
// value map plus the declaration order.
func objTableEnum(t *testing.T, header string) (map[string]uint64, []string) {
	t.Helper()
	values := make(map[string]uint64)
	var order []string
	for _, m := range reTableEnumRow.FindAllStringSubmatch(header, -1) {
		v, err := strconv.ParseUint(m[2], 0, 64)
		if err != nil {
			t.Fatalf("enumerator %s value %q: %v", m[1], m[2], err)
		}
		values[m[1]] = v
		order = append(order, m[1])
	}
	if len(order) == 0 {
		t.Fatalf("no enumerator parsed from header:\n%s", header)
	}
	return values, order
}

// objTableNames parses the emitted name-array initializer.
func objTableNames(t *testing.T, source string) []string {
	t.Helper()
	start := strings.Index(source, "= {")
	if start < 0 {
		t.Fatalf("name array initializer not found in source:\n%s", source)
	}
	rest := source[start:]
	end := strings.Index(rest, "};")
	if end < 0 {
		t.Fatalf("name array initializer not terminated in source:\n%s", source)
	}
	var names []string
	for _, m := range reCString.FindAllStringSubmatch(rest[:end], -1) {
		names = append(names, m[1])
	}
	return names
}

// TestConstGenTable covers the CP 5.12a Tier 0 constant typing rule (consts.go)
// and the `tartarus gen table` emitter plus X-macro importer (table.go).
func TestConstGenTable(t *testing.T) {
	// Q4: rendering the same spec twice is byte-identical, views included.
	t.Run("table_regenerates", func(t *testing.T) {
		spec := opTableSpec()
		spec.Views = []TableView{{Template: "views/printer.tmpl", Output: "t_op_printer.c"}}
		view := []byte("static const char *const t_op_printer[] = {\n{{range .Rows}}    \"{{.Text}}\",\n{{end}}};\n")
		read := func(rel string) ([]byte, error) {
			if rel != "views/printer.tmpl" {
				return nil, errors.New("unexpected view " + rel)
			}
			return view, nil
		}
		first, err := RenderTable(spec, read)
		if err != nil {
			t.Fatalf("RenderTable: %v", err)
		}
		second, err := RenderTable(spec, read)
		if err != nil {
			t.Fatalf("RenderTable (second): %v", err)
		}
		if len(first) != 3 {
			t.Fatalf("emitted %d files, want 3 (header, source, view)", len(first))
		}
		for i := range first {
			if first[i].RelPath != second[i].RelPath || first[i].Body != second[i].Body {
				t.Fatalf("file %d (%q vs %q) is not byte-identical across runs", i, first[i].RelPath, second[i].RelPath)
			}
		}
		if first[2].RelPath != "t_op_printer.c" {
			t.Fatalf("view output path = %q, want t_op_printer.c", first[2].RelPath)
		}
	})

	// Q4: COUNT agrees with the name-array length and the row count, and a dense
	// table proves last + 1 == COUNT.
	t.Run("table_counts_agree", func(t *testing.T) {
		files, err := RenderTable(opTableSpec(), nil)
		if err != nil {
			t.Fatalf("RenderTable: %v", err)
		}
		header, source := files[0].Body, files[1].Body
		if files[0].RelPath != "t_op.h" || files[1].RelPath != "t_op.c" {
			t.Fatalf("emitted %q and %q, want t_op.h and t_op.c", files[0].RelPath, files[1].RelPath)
		}
		values, order := objTableEnum(t, header)
		names := objTableNames(t, source)
		count, ok := values["T_OP_COUNT"]
		if !ok {
			t.Fatalf("T_OP_COUNT missing from header:\n%s", header)
		}
		if count != uint64(len(names)) || count != uint64(len(opTableSpec().Rows)) {
			t.Fatalf("T_OP_COUNT = %d, names = %d, rows = %d", count, len(names), len(opTableSpec().Rows))
		}
		if got := strings.Join(names, ","); got != "add,sub,mul" {
			t.Fatalf("names = %q, want add,sub,mul", got)
		}
		opChecks, err := TableStaticChecks(opTableSpec())
		if err != nil {
			t.Fatalf("TableStaticChecks: %v", err)
		}
		// 0x01..0x03 is not the dense 0..n-1 range: only the array-length check.
		if len(opChecks) != 1 || !strings.Contains(opChecks[0].Expr, "sizeof(t_op_names) / sizeof(t_op_names[0]) == (unsigned long)T_OP_COUNT") {
			t.Fatalf("non-dense table checks = %+v", opChecks)
		}
		if !strings.HasPrefix(header, "#ifndef T_OP_H\n#define T_OP_H\n") || !strings.HasSuffix(header, "#endif\n") {
			t.Fatalf("table header lacks its include guard:\n%s", header)
		}
		_ = order

		dense := TableSpec{Name: "t_kind", Rows: []TableRow{{Tag: "ADD"}, {Tag: "SUB"}, {Tag: "MUL"}}}
		denseFiles, err := RenderTable(dense, nil)
		if err != nil {
			t.Fatalf("RenderTable(dense): %v", err)
		}
		denseValues, denseOrder := objTableEnum(t, denseFiles[0].Body)
		denseNames := objTableNames(t, denseFiles[1].Body)
		denseCount, ok := denseValues["T_KIND_COUNT"]
		if !ok {
			t.Fatalf("T_KIND_COUNT missing from dense header:\n%s", denseFiles[0].Body)
		}
		if denseCount != uint64(len(denseNames)) {
			t.Fatalf("T_KIND_COUNT = %d, names = %d", denseCount, len(denseNames))
		}
		lastTag := denseOrder[len(denseOrder)-2]
		if denseValues[lastTag]+1 != denseCount {
			t.Fatalf("dense table: %s + 1 = %d, want COUNT = %d", lastTag, denseValues[lastTag]+1, denseCount)
		}
		denseChecks, err := TableStaticChecks(dense)
		if err != nil {
			t.Fatalf("TableStaticChecks(dense): %v", err)
		}
		if len(denseChecks) != 2 || denseChecks[1].Expr != "(unsigned long)T_KIND_MUL + 1UL == (unsigned long)T_KIND_COUNT" {
			t.Fatalf("dense table checks = %+v", denseChecks)
		}
	})

	// Q4: a slice-local view template expands over the same rows.
	t.Run("view_template", func(t *testing.T) {
		spec := opTableSpec()
		spec.Views = []TableView{{Template: "views/printer.tmpl", Output: "t_op_printer.c"}}
		view := "/* {{upper .Name}}: {{len .Rows}} rows */\n" +
			"static const char *const t_op_printer[] = {\n{{range .Rows}}    \"{{.Text}}\",\n{{end}}};\n" +
			"/* {{lower \"ADD\"}} */\n"
		files, err := RenderTable(spec, func(string) ([]byte, error) { return []byte(view), nil })
		if err != nil {
			t.Fatalf("RenderTable: %v", err)
		}
		var printer string
		for _, f := range files {
			if f.RelPath == "t_op_printer.c" {
				printer = f.Body
			}
		}
		if printer == "" {
			t.Fatalf("view output t_op_printer.c was not emitted")
		}
		for _, want := range []string{"/* T_OP: 3 rows */", `"add",`, `"sub",`, `"mul",`, "/* add */"} {
			if !strings.Contains(printer, want) {
				t.Errorf("view output is missing %q:\n%s", want, printer)
			}
		}
	})

	// Q4: an imported X-macro renders exactly like the hand-written spec, and the
	// note lists every source line the importer dropped.
	t.Run("from_xmacro_roundtrip", func(t *testing.T) {
		const macro = `/* op table, imported from the preprocessor era */
#include "t_op.h"

#define OPS(X) \
    X(ADD, 0x01, plus) \
    X(SUB, 0x02, minus)
`
		imported, note, err := TableFromXMacro(macro)
		if err != nil {
			t.Fatalf("TableFromXMacro: %v", err)
		}
		if imported.Name != "ops" || imported.Prefix != "OPS_" {
			t.Fatalf("imported table = %q/%q, want ops/OPS_", imported.Name, imported.Prefix)
		}
		for _, want := range []string{`dropped: /* op table, imported from the preprocessor era */`, `dropped: #include "t_op.h"`} {
			if !strings.Contains(note, want) {
				t.Errorf("note is missing %q:\n%s", want, note)
			}
		}
		want := TableSpec{Name: "ops", Prefix: "OPS_", Rows: []TableRow{
			{Tag: "ADD", Value: "0x01", Text: "add", Fields: map[string]string{"arg3": "plus"}},
			{Tag: "SUB", Value: "0x02", Text: "sub", Fields: map[string]string{"arg3": "minus"}},
		}}
		gotFiles, err := RenderTable(imported, nil)
		if err != nil {
			t.Fatalf("RenderTable(imported): %v", err)
		}
		wantFiles, err := RenderTable(want, nil)
		if err != nil {
			t.Fatalf("RenderTable(want): %v", err)
		}
		if len(gotFiles) != len(wantFiles) {
			t.Fatalf("imported spec emitted %d files, want %d", len(gotFiles), len(wantFiles))
		}
		for i := range gotFiles {
			if gotFiles[i].RelPath != wantFiles[i].RelPath || gotFiles[i].Body != wantFiles[i].Body {
				t.Fatalf("%s differs from the hand-written equivalent:\nimported:\n%s\nwant:\n%s",
					gotFiles[i].RelPath, gotFiles[i].Body, wantFiles[i].Body)
			}
		}
	})

	// Q3: a float becomes t_const_<name>, keeps the literal verbatim and proves
	// the double bit pattern.
	t.Run("t_const_float", func(t *testing.T) {
		rows := []ConstRow{{Name: "pi", Kind: string(ConstFloat), Value: "3.14159265358979323846", Scope: "file", Funcs: 1}}
		_, src, checks, err := EmitConsts(rows, PortableIntMax, false, "c89")
		if err != nil {
			t.Fatalf("EmitConsts: %v", err)
		}
		if !strings.Contains(src, "static const double t_const_pi = 3.14159265358979323846;") {
			t.Fatalf("float declaration is missing or was rewritten:\n%s", src)
		}
		if strings.Contains(src, "static inline") {
			t.Fatalf("c89 output must not emit a static inline accessor:\n%s", src)
		}
		if len(checks) != 1 || checks[0].Bits != math.Float64bits(math.Pi) || checks[0].Kind != string(ConstFloat) {
			t.Fatalf("float static check = %+v, want the bits of math.Pi", checks)
		}
		_, src99, _, err := EmitConsts(rows, PortableIntMax, false, "c99")
		if err != nil {
			t.Fatalf("EmitConsts(c99): %v", err)
		}
		if !strings.Contains(src99, "static inline double t_pi(void) { return t_const_pi; }") {
			t.Fatalf("c99 accessor is missing:\n%s", src99)
		}
	})

	// Q1/Q5: the 16-bit-safe typing rule.
	t.Run("classify_16bit", func(t *testing.T) {
		cases := []struct {
			name    string
			row     ConstRow
			want    ConstForm
			wantErr bool
		}{
			{"count_fits_enum", ConstRow{Name: "T_COUNT", Kind: string(ConstCount), Value: "0x7FFF", Scope: "header"}, FormEnum, false},
			{"mask_header_extern", ConstRow{Name: "T_MASK", Kind: string(ConstMask), Value: "0x8000", Scope: "header"}, FormExternConst, false},
			{"file_block_scope", ConstRow{Name: "T_JU", Kind: string(ConstUnsignedValue), Value: "0xD800", Scope: "file", Funcs: 1}, FormStaticConstBlock, false},
			{"file_multi_func", ConstRow{Name: "T_JU", Kind: string(ConstUnsignedValue), Value: "0xD800", Scope: "file", Funcs: 2}, FormStaticConstFile, false},
			{"count_too_big", ConstRow{Name: "T_BIG", Kind: string(ConstCount), Value: "40000"}, "", true},
			{"negative_discriminant", ConstRow{Name: "T_NONE", Kind: string(ConstDiscriminant), Value: "-1"}, FormEnum, false},
			{"crypto_table_never_enum", ConstRow{Name: "T_SBOX", Kind: string(ConstCryptoTable), Value: "0x01", Scope: "file", Funcs: 2}, FormStaticConstFile, false},
		}
		for _, tc := range cases {
			got, err := ClassifyConst(tc.row, PortableIntMax)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("%s: expected an error, got %q", tc.name, got)
				}
				if !strings.Contains(err.Error(), "does not fit the lane int") {
					t.Fatalf("%s: error %v must explain the lane int bound", tc.name, err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got != tc.want {
				t.Fatalf("%s: form = %q, want %q", tc.name, got, tc.want)
			}
		}
	})

	// Q1: an enumerator initializer is a bare literal, never a cast.
	t.Run("no_cast_in_enum", func(t *testing.T) {
		rows := []ConstRow{
			{Name: "T_COUNT", Kind: string(ConstCount), Value: "0x7FFF", Scope: "header"},
			{Name: "T_NONE", Kind: string(ConstDiscriminant), Value: "-1", Scope: "header"},
			{Name: "T_MASK", Kind: string(ConstMask), Value: "0x8000", Scope: "header"},
		}
		hdr, src, checks, err := EmitConsts(rows, PortableIntMax, false, "c89")
		if err != nil {
			t.Fatalf("EmitConsts: %v", err)
		}
		blocks := reEnumBlock.FindAllString(hdr, -1)
		if len(blocks) != 2 {
			t.Fatalf("emitted %d enum blocks, want 2:\n%s", len(blocks), hdr)
		}
		for _, b := range blocks {
			for _, banned := range []string{"(t_u32)", "(t_i32)"} {
				if strings.Contains(b, banned) {
					t.Fatalf("enum block contains the cast %q: %s", banned, b)
				}
			}
		}
		if !strings.Contains(hdr, "extern const t_u32 T_MASK;") {
			t.Fatalf("mask header export is missing:\n%s", hdr)
		}
		// U, never UL: an unsigned long initializer narrows into t_u32 on LP64.
		if !strings.Contains(src, "const t_u32 T_MASK = 0x8000U;") {
			t.Fatalf("mask definition is missing or not U-suffixed:\n%s", src)
		}
		want := map[string]string{
			"T_COUNT": "T_COUNT == 0x7FFF",
			"T_NONE":  "T_NONE == -1",
			"T_MASK":  "0x8000UL <= 0xFFFFFFFFUL",
		}
		for _, c := range checks {
			if got := c.ManifestCheck().Expr; got != want[c.Name] {
				t.Errorf("%s manifest check = %q, want %q", c.Name, got, want[c.Name])
			}
		}
		for name, text := range map[string]string{"header": hdr, "source": src} {
			if strings.Contains(text, "#define") {
				t.Fatalf("%s emitted a macro definition:\n%s", name, text)
			}
		}
		if len(checks) != len(rows) {
			t.Fatalf("emitted %d static checks, want %d", len(checks), len(rows))
		}
	})

	// Q3: the u64 form is gated on the lane providing t_u64.
	t.Run("u64_gated", func(t *testing.T) {
		rows := []ConstRow{{Name: "T_HASH", Kind: string(ConstU64), Value: "0x1234567890ABCDEF", Scope: "file"}}
		if _, _, _, err := EmitConsts(rows, PortableIntMax, false, "c89"); err == nil ||
			!strings.Contains(err.Error(), "t_u64 is not available") {
			t.Fatalf("expected the t_u64 gate, got %v", err)
		}
		_, src, checks, err := EmitConsts(rows, PortableIntMax, true, "c89")
		if err != nil {
			t.Fatalf("EmitConsts(haveU64): %v", err)
		}
		if !strings.Contains(src, "static const t_u64 t_const_t_hash = 0x1234567890ABCDEF;") {
			t.Fatalf("u64 declaration is missing:\n%s", src)
		}
		if len(checks) != 1 || checks[0].Bits != 0x1234567890ABCDEF {
			t.Fatalf("u64 static check = %+v", checks)
		}
	})

	// Q4: `gen check` replays a recorded `gen table` command byte-for-byte,
	// view included, and a hand edit of any output fails it.
	t.Run("gen_check_replays_table", func(t *testing.T) {
		root, err := FindRepoRoot(".")
		if err != nil {
			t.Fatalf("FindRepoRoot: %v", err)
		}
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(root, "examples", "ringbuf"))); err != nil {
			t.Fatalf("copy ringbuf: %v", err)
		}
		spec := TableSpec{Name: "ops", Rows: []TableRow{{Tag: "ADD"}, {Tag: "SUB"}},
			Views: []TableView{{Template: "views/short.tmpl", Output: "ops_short.c"}}}
		raw, _ := json.Marshal(spec)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(os.WriteFile(filepath.Join(dir, "ops.json"), raw, 0o644))
		must(os.MkdirAll(filepath.Join(dir, "views"), 0o755))
		must(os.WriteFile(filepath.Join(dir, "views", "short.tmpl"),
			[]byte("static const char ops_short[] = \"{{range .Rows}}{{lower .Tag}} {{end}}\";\n"), 0o644))
		res, err := GenerateTable(dir, "ops.json", "gen", false)
		must(err)
		m, err := contract.LoadManifest(dir)
		must(err)
		m.Generated = append(m.Generated, contract.GeneratedEntry{Tool: ToolName, Version: "0.4.0",
			Inputs: []string{"ops.json", "views/short.tmpl"}, Outputs: res.Files, Command: res.Command})
		body, _ := json.MarshalIndent(m, "", "  ")
		must(os.WriteFile(filepath.Join(dir, "tartarus.json"), body, 0o644))
		if r, err := CheckSlice(nil, dir); err != nil || !r.Pass() || r.CheckedEntries != 1 {
			t.Fatalf("gen check after gen table: %+v, %v", r, err)
		}
		f, err := os.OpenFile(filepath.Join(dir, "ops_short.c"), os.O_APPEND|os.O_WRONLY, 0)
		must(err)
		_, _ = f.WriteString("/* hand edit */\n")
		must(f.Close())
		if r, err := CheckSlice(nil, dir); err != nil || r.Pass() {
			t.Fatalf("gen check passed a hand-edited view output: %+v, %v", r, err)
		}
	})
}
