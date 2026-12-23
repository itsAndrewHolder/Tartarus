package coresize

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// clone copies a table through its written form.
func clone(t *testing.T, table *Table) *Table {
	t.Helper()
	c, err := Parse(table.Format())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestCoreSizeTable (CP 9.13g): docs/core-size.json has a row for every core on
// every lane that measures it, for today's code. That the numbers are the
// measured ones is TestCoreSizesE2E.
func TestCoreSizeTable(t *testing.T) {
	root := repoRoot(t)
	cores, err := Cores(root)
	if err != nil {
		t.Fatal(err)
	}
	table, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range table.CheckRows(cores) {
		t.Errorf("%s (new code: make core-sizes-record CORES=\"t_x ...\" REASON=\"...\")", p)
	}
	rows := 0
	for name, c := range table.Cores {
		if len(c.Lanes) < 5 {
			t.Errorf("%s: only %d rows", name, len(c.Lanes))
		}
		rows += len(c.Lanes)
	}
	if len(table.Cores) < 32 || rows < 208 {
		t.Errorf("%d cores and %d rows, want at least 32 and 208", len(table.Cores), rows)
	}

	// Failing examples on the real table: what is missing is named, and the
	// table itself is never where the list of rows comes from.
	for _, c := range []struct {
		name string
		edit func(*Table)
		want []string
	}{
		{"missing core", func(x *Table) { delete(x.Cores, "t_diff") }, []string{"t_diff: no entry for the core"}},
		{"missing row", func(x *Table) { delete(x.Cores["t_diff"].Lanes, "dos16") }, []string{"t_diff dos16: no row"}},
		{"missing compiler", func(x *Table) { delete(x.Compilers, "dos16") }, []string{"dos16: no compiler version"}},
		{"row of a lane that measures nothing", func(x *Table) {
			x.Cores["t_atomic"].Lanes["win-llp64-mingw"] = diag.SectionBytes{Text: 1}
		}, []string{"t_atomic win-llp64-mingw: a row, but L4-size does not measure the core there"}},
		{"two DOS rows", func(x *Table) {
			x.Cores["t_diff"].Lanes["dos32"] = diag.SectionBytes{Text: 1}
		}, []string{"t_diff dos32: a row, but L4-size does not measure the core there"}},
		{"unknown core", func(x *Table) { x.Cores["t_gone"] = x.Cores["t_diff"] }, []string{"t_gone: an entry, but no such core"}},
		{"changed code", func(x *Table) {
			c := x.Cores["t_diff"]
			c.Code = strings.Repeat("0", 64)
			x.Cores["t_diff"] = c
		}, []string{"t_diff: the core's code changed since its sizes were recorded"}},
		{"no reason", func(x *Table) {
			c := x.Cores["t_diff"]
			c.Reason = " "
			x.Cores["t_diff"] = c
		}, []string{"t_diff: no reason"}},
	} {
		x := clone(t, table)
		c.edit(x)
		for _, want := range c.want {
			if got := x.CheckRows(cores); !slices.Contains(got, want) {
				t.Errorf("%s: %q, want %q", c.name, got, want)
			}
		}
	}
	x := clone(t, table)
	for name := range x.Cores {
		delete(x.Cores[name].Lanes, "leon3-bare")
	}
	delete(x.Compilers, "leon3-bare")
	n := 0
	for _, p := range x.CheckRows(cores) {
		if strings.HasSuffix(p, " leon3-bare: no row") {
			n++
		}
	}
	if n != len(cores) {
		t.Errorf("missing lane: %d of %d cores named", n, len(cores))
	}
	if got := NewTable().CheckRows(cores); len(got) < len(cores) {
		t.Errorf("empty table: only %q", got)
	}
}

func TestParseRefusesOtherForms(t *testing.T) {
	table := NewTable()
	table.Compilers["dos16"] = "wcc: V1 <beta> & more"
	table.Cores["t_a"] = Core{Code: "ab", Reason: "first", Lanes: map[string]diag.SectionBytes{"dos16": {Text: 10, ROData: 2}}}
	good := string(table.Format())
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(good)) {
		t.Fatal("the written table is not JSON")
	}
	for name, edit := range map[string][2]string{
		"missing section":  {`, "bss": 0`, ``},
		"key given twice":  {`"text": 10,`, `"text": 5, "text": 10,`},
		"unknown key":      {`"data": 0,`, `"data": 0, "stack": 4,`},
		"negative size":    {`"rodata": 2`, `"rodata": -2`},
		"fraction":         {`"rodata": 2`, `"rodata": 2.5`},
		"size as a string": {`"rodata": 2`, `"rodata": "2"`},
		"other gate":       {`"gate": "L4-size"`, `"gate": "L4-other"`},
		"other schema":     {`"schema": 1`, `"schema": 2`},
		"cut":              {"\n }\n}\n", "\n"},
		"row given twice":  {`"dos16": {"text"`, `"dos16": {"text": 1, "rodata": 1, "data": 0, "bss": 0}, "dos16": {"text"`},
	} {
		if strings.Count(good, edit[0]) != 1 {
			t.Fatalf("%s: %q is not in the table once", name, edit[0])
		}
		if _, err := Parse([]byte(strings.Replace(good, edit[0], edit[1], 1))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func fixture() (*Table, map[string]Info, map[string]Measured) {
	lanesOf := []string{"dos16", "leon3-bare", "win-llp64-clang-cl"}
	cores := map[string]Info{"t_a": {Code: "a1", Lanes: lanesOf}, "t_b": {Code: "b1", Lanes: lanesOf}}
	got := map[string]Measured{}
	table := NewTable()
	for name, info := range cores {
		m := Measured{Lanes: map[string]diag.SectionBytes{}, Compilers: map[string]string{}}
		for _, lane := range lanesOf {
			m.Lanes[lane] = diag.SectionBytes{Text: 1000, ROData: 100, Data: 20}
			m.Compilers[lane] = "cc: 1.0 for " + lane
		}
		got[name] = m
		table.Cores[name] = Core{Code: info.Code, Reason: "first", Lanes: maps.Clone(m.Lanes)}
		maps.Copy(table.Compilers, m.Compilers)
	}
	return table, cores, got
}

func TestCheckSizes(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*Table, Measured)
		sdk  bool
		want []string
	}{
		{"as recorded", func(*Table, Measured) {}, true, nil},
		{"grew", func(_ *Table, m Measured) {
			m.Lanes["dos16"] = diag.SectionBytes{Text: 1001, ROData: 100, Data: 20}
		}, true, []string{"t_a dos16 .text grew: 1000 -> 1001 bytes"}},
		{"shrank", func(_ *Table, m Measured) {
			m.Lanes["dos16"] = diag.SectionBytes{Text: 999, ROData: 100, Data: 20}
		}, true, []string{"t_a dos16 .text shrank: 1000 -> 999 bytes"}},
		{"moved between sections", func(_ *Table, m Measured) {
			m.Lanes["dos16"] = diag.SectionBytes{Text: 990, ROData: 100, Data: 20, BSS: 10}
		}, true, []string{"t_a dos16 .text shrank: 1000 -> 990 bytes", "t_a dos16 .bss grew: 0 -> 10 bytes"}},
		{"lane not measured", func(_ *Table, m Measured) { delete(m.Lanes, "leon3-bare") }, true, []string{"t_a leon3-bare: not measured"}},
		{"no Microsoft SDK", func(_ *Table, m Measured) { delete(m.Lanes, "win-llp64-clang-cl") }, false, nil},
		{"Microsoft SDK there, lane failed", func(_ *Table, m Measured) { delete(m.Lanes, "win-llp64-clang-cl") }, true, []string{"t_a win-llp64-clang-cl: not measured"}},
		{"no row", func(x *Table, _ Measured) { delete(x.Cores["t_a"].Lanes, "dos16") }, true, []string{"t_a dos16: no row"}},
		{"a lane too many", func(_ *Table, m Measured) { m.Lanes["dos32"] = m.Lanes["dos16"] }, true, []string{"t_a dos32: measured, but the core should have no row there"}},
		{"another compiler", func(_ *Table, m Measured) { m.Compilers["dos16"] = "cc: 2.0" }, true, []string{`t_a dos16: compiled by "cc: 2.0", recorded with "cc: 1.0 for dos16"`}},
	} {
		table, cores, got := fixture()
		c.edit(table, got["t_a"])
		if bad := table.CheckSizes("t_a", cores["t_a"], got["t_a"], c.sdk); !slices.Equal(bad, c.want) {
			t.Errorf("%s: %q, want %q", c.name, bad, c.want)
		}
	}
}

func TestFromReport(t *testing.T) {
	own := &diag.SectionBytes{Text: 7}
	gate := func(status string, sizes ...diag.LaneSize) diag.Report {
		g := diag.GateResult{Name: Gate, Status: status, Sizes: sizes}
		for _, s := range sizes {
			g.Provenance = append(g.Provenance, diag.ProvenanceEntry{Lane: s.Lane, Toolchain: "wcc", ToolchainVersion: "V1"})
		}
		return diag.Report{Slice: "t_a", Gates: []diag.GateResult{g}}
	}
	got, err := FromReport(gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Text: 900, Own: own}))
	if err != nil || got.Lanes["dos16"].Text != 7 || got.Compilers["dos16"] != "wcc: V1" {
		t.Fatalf("%+v, %v", got, err)
	}
	silent := gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Own: own})
	silent.Gates[0].Provenance[0].ToolchainVersion = ""
	unnamed := gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Own: own})
	unnamed.Gates[0].Provenance = nil
	two := gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Own: own})
	two.Gates[0].Provenance = append(two.Gates[0].Provenance, diag.ProvenanceEntry{Lane: "dos16", Toolchain: "wcc", ToolchainVersion: "V2"})
	for name, rep := range map[string]diag.Report{
		"no compiler named":   unnamed,
		"two compilers":       two,
		"no gate":             {Slice: "t_a"},
		"failed gate":         gate(diag.StatusFail, diag.LaneSize{Lane: "dos16", Own: own}),
		"skipped gate":        gate(diag.StatusSkipped),
		"nothing measured":    gate(diag.StatusPass),
		"no own share":        gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Text: 900}),
		"measured twice":      gate(diag.StatusPass, diag.LaneSize{Lane: "dos16", Own: own}, diag.LaneSize{Lane: "dos16", Own: own}),
		"compiler is unknown": silent,
	} {
		if got, err := FromReport(rep); err == nil {
			t.Errorf("%s: %+v, want an error", name, got)
		}
	}
}

func TestRecord(t *testing.T) {
	bigger := diag.SectionBytes{Text: 1100, ROData: 100, Data: 20}

	table, cores, got := fixture()
	got["t_a"].Lanes["dos16"] = bigger
	cores["t_a"] = Info{Code: "a2", Lanes: cores["t_a"].Lanes}
	before := string(table.Format())
	for _, reason := range []string{"", "  ", "first"} {
		if err := table.Record([]string{"t_a"}, reason, cores, got); err == nil {
			t.Errorf("reason %q: a core that grew was recorded without a reason of its own", reason)
		}
	}
	if string(table.Format()) != before {
		t.Error("a refused record changed the table")
	}
	if err := table.Record([]string{"t_a"}, "a longer key", cores, got); err != nil {
		t.Fatal(err)
	}
	a := table.Cores["t_a"]
	if a.Code != "a2" || a.Reason != "a longer key" || a.Lanes["dos16"] != bigger || table.Cores["t_b"].Reason != "first" {
		t.Errorf("recorded %+v", table.Cores)
	}
	if bad := append(table.CheckRows(cores), table.CheckSizes("t_a", cores["t_a"], got["t_a"], true)...); len(bad) != 0 {
		t.Errorf("after the record: %q", bad)
	}

	// Growth without new code is recorded with the old reason: the guard sees
	// the same code and asks for a signature.
	table, cores, got = fixture()
	got["t_a"].Lanes["dos16"] = bigger
	if err := table.Record([]string{"t_a"}, "whatever", cores, got); err != nil {
		t.Fatal(err)
	}
	if a := table.Cores["t_a"]; a.Code != "a1" || a.Reason != "first" || a.Lanes["dos16"] != bigger {
		t.Errorf("recorded %+v", a)
	}

	// A new compiler moves every core or none.
	table, cores, got = fixture()
	for _, m := range got {
		m.Compilers["dos16"] = "cc: 2.0"
	}
	if err := table.Record([]string{"t_a"}, "", cores, got); err == nil || !strings.Contains(err.Error(), "t_b is missing") {
		t.Errorf("half a compiler change: %v", err)
	}
	if err := table.Record([]string{"t_a", "t_b"}, "", cores, got); err != nil || table.Compilers["dos16"] != "cc: 2.0" {
		t.Errorf("compiler change: %v, %q", err, table.Compilers["dos16"])
	}
	table, cores, got = fixture()
	got["t_a"].Compilers["dos16"] = "cc: 2.0"
	if err := table.Record([]string{"t_a", "t_b"}, "", cores, got); err == nil {
		t.Error("two compilers for one lane were recorded")
	}
	if err := NewTable().Record([]string{"t_a", "t_b"}, "x", cores, got); err == nil {
		t.Error("two compilers for one lane were recorded in a new table")
	}

	// The compiler of a lane goes with the last row there.
	table, cores, got = fixture()
	for name := range cores {
		cores[name] = Info{Code: cores[name].Code, Lanes: []string{"dos16"}}
	}
	if err := table.Record([]string{"t_a", "t_b"}, "", cores, got); err != nil || len(table.CheckRows(cores)) != 0 {
		t.Errorf("lanes gone: %v, %q", err, table.CheckRows(cores))
	}

	table, cores, got = fixture()
	delete(got["t_a"].Lanes, "win-llp64-clang-cl")
	if err := table.Record([]string{"t_a"}, "x", cores, got); err == nil {
		t.Error("a record without a lane")
	}
	if err := table.Record([]string{"t_c"}, "x", cores, got); err == nil {
		t.Error("a record of an unknown core")
	}
}

func TestCanonical(t *testing.T) {
	same := func(a, b string) {
		t.Helper()
		if x, y := Canonical(a, 0), Canonical(b, 0); x != y {
			t.Errorf("%q and %q differ: %q, %q", a, b, x, y)
		}
	}
	differ := func(a, b string) {
		t.Helper()
		if x := Canonical(a, 0); x == Canonical(b, 0) {
			t.Errorf("%q and %q are the same: %q", a, b, x)
		}
	}
	same("int a; /* one */", "int a;\n\n/* another\n comment */\n")
	same("int a; // one\nint b;", "int a;\nint b; // two")
	same("a/**/b", "a b")
	same("x = y + 1 ;", "x=y+1;")
	same("f( a,b )", "f(a, b)")
	same("a / *b", "a/ *b")
	same("#define A \\\n 1\n", "#define A  1 /* why */\n")
	same("#define A /* two\nlines */ 1\nint x;", "#define A 1\nint x;")
	same("int a;\r\nint b;", "int a;\nint b;")
	differ("a/**/b", "ab")
	differ("a + +b", "a++b")
	differ("a - -b", "a--b")
	differ(`x = "/* text */";`, `x = "";`)
	differ(`x = "// text";`, `x = "";`)
	differ(`x = "a  b";`, `x = "a b";`)
	differ(`c = '"'; /* a */ d();`, `c = '"'; d(1);`)
	differ(`s = "\"/*"; a(); s = "*/";`, `s = "\"/*"; b(); s = "*/";`)
	differ("#define F (x)\n", "#define F(x)\n")
	differ("#define A 1\nint x;", "#define A 1 int x;")
	differ("return 1;", "return 2;")
	if a, b := Canonical("nop\n nop\n", '#'), Canonical("nop nop\n", '#'); a == b {
		t.Errorf("two assembly statements became one: %q", a)
	}
	for _, c := range []struct{ name, a, b, other string }{
		{"t.x86_64.S", "\tret # don't\n#define X(a) #a\n", "ret\n#define X(a) #a\n", "ret\n#define X(a) #b\n"},
		{"t.sparc64.S", "\tretl ! why\n\tnop\n", "retl\nnop ! \"slot\n", "retl\nadd ! slot\n"},
		{"t.asm", "\tret ; why\n", "ret\n", "ret 2 ; why\n"},
	} {
		sign := assemblerComment(c.name)
		if x, y := Canonical(c.a, sign), Canonical(c.b, sign); x != y {
			t.Errorf("%s: a comment counts as code: %q, %q", c.name, x, y)
		}
		if x, y := Canonical(c.a, sign), Canonical(c.other, sign); x == y {
			t.Errorf("%s: new code is not seen: %q", c.name, x)
		}
	}
}

// writeCore writes a small core with everything the digest must and must not
// read.
func writeCore(t *testing.T, dir string, files map[string]string) *contract.Manifest {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var m contract.Manifest
	if err := json.Unmarshal([]byte(files[contract.ManifestFilename]), &m); err != nil {
		t.Fatal(err)
	}
	return &m
}

func coreFiles() map[string]string {
	return map[string]string{
		contract.ManifestFilename: `{"name": "t_a", "header": "t_a.h", "sources": ["t_a.c", "t_a_pair.c", "t_a.x86_64.S"],
 "source_when": {"t_a_pair.c": {"u64_backend": "pair"}, "test_t_a.c": {"os_backend": "posix"}},
 "generated": [{"outputs": ["t_a_gen.h", "t_a_gen.c"]}], "tests": ["test_t_a.c"]}`,
		"t_a.h":        "#ifndef T_A_H\n#define T_A_H\n#include \"t_dep.h\"\nint t_a(void); /* the \"thing\" */\n#endif\n",
		"t_a.c":        "#include \"t_a.h\"\n#  include \"t_a_priv.h\"\nint t_a(void)\n{\n    return A + 'a' + \"/* no comment */\"[0]; // why\n}\n",
		"t_a_priv.h":   "#include \"t_a_deep.h\"\n#include \"t_a.h\"\n#define A \\\n    1\n",
		"t_a_deep.h":   "#define DEEP 1\n",
		"t_a_pair.c":   "int t_a_pair(void) { return 0; }\n",
		"t_a.x86_64.S": "#define X 1\n\t.text\nt_a_asm:\n\tret\n",
		"t_a_gen.h":    "int t_a_gen(void);\n",
		"t_a_gen.c":    "#include \"t_a_gen.h\"\nint t_a_gen(void) { return 3; }\n",
		"test_t_a.c":   "#include \"t_a.h\"\nint main(void) { return t_a(); }\n",
		"unused.h":     "#define UNUSED 1\n",
	}
}

func TestDigest(t *testing.T) {
	digest := func(edit func(map[string]string)) string {
		t.Helper()
		files := coreFiles()
		edit(files)
		dir := t.TempDir()
		d, err := Digest(dir, writeCore(t, dir, files))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	base := digest(func(map[string]string) {})
	replace := func(name, old, with string) func(map[string]string) {
		return func(f map[string]string) {
			t.Helper()
			if strings.Count(f[name], old) != 1 {
				t.Fatalf("%q is not in %s once", old, name)
			}
			f[name] = strings.Replace(f[name], old, with, 1)
		}
	}
	for name, edit := range map[string]func(map[string]string){
		"a comment":          replace("t_a.c", "// why", "// because"),
		"white space":        replace("t_a.c", "A + 'a'", "A  +\n\t'a'"),
		"the test":           replace("test_t_a.c", "t_a()", "t_a() + 1"),
		"an unused file":     replace("unused.h", "1", "2"),
		"order of sources":   replace(contract.ManifestFilename, `"t_a.c", "t_a_pair.c"`, `"t_a_pair.c", "t_a.c"`),
		"a test's condition": replace(contract.ManifestFilename, `"os_backend": "posix"`, `"os_backend": "uart"`),
	} {
		if digest(edit) != base {
			t.Errorf("%s changed the digest", name)
		}
	}
	for name, edit := range map[string]func(map[string]string){
		"the source":              replace("t_a.c", "'a'", "'b'"),
		"text in a string":        replace("t_a.c", "no comment", "a comment"),
		"the header":              replace("t_a.h", "int t_a", "long t_a"),
		"a private header":        replace("t_a_priv.h", "1", "2"),
		"a header behind it":      replace("t_a_deep.h", "1", "2"),
		"the assembly":            replace("t_a.x86_64.S", "ret", "nop\n\tret"),
		"a generated source":      replace("t_a_gen.c", "3", "4"),
		"a generated header":      replace("t_a_gen.h", "int", "long"),
		"a source's lane":         replace(contract.ManifestFilename, `"pair"}`, `"native"}`),
		"a source out of the set": replace(contract.ManifestFilename, `"t_a.c", "t_a_pair.c"`, `"t_a.c"`),
	} {
		if digest(edit) == base {
			t.Errorf("%s left the digest as it was", name)
		}
	}
	dir := t.TempDir()
	files := coreFiles()
	delete(files, "t_a_pair.c")
	if _, err := Digest(dir, writeCore(t, dir, files)); err == nil {
		t.Error("a missing source has a digest")
	}
}
