package gates

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// asmTestSymbols is the prover's symbol table of a program that calls f1 to f8 with
// these declarations, and that has no body for them:
//
//	t_u32 f1(t_u32 *dst, const t_u32 *src, volatile t_u32 *vol, void *raw, t_u8 b[4]);
//	void f2(rec_t *r, const rec_t *cr, lst_t *l, const un_t *u, struct hidden *h);
//	void f3(cb_t cb, t_u32 **pp, const t_u32 **cp, t_u32 *const *pc, rec_t byval);
//	void f4(t_u32 *, int);
//	void f5();
//	void f6(t_u32 (*rows)[3], const volatile t_u32 *cv, ...);
//	t_u8 *f7(void);
//	void f8(t_u32 *here); (in the source file itself)
func asmTestSymbols(t *testing.T) symbolTable {
	t.Helper()
	raw, err := os.ReadFile("testdata/asm_symbols.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := readSymbolTable(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// TestAsmFrameFits (CP 9.14a): what the gate refuses of a frame, and which line the
// finding shows.
func TestAsmFrameFits(t *testing.T) {
	table := asmTestSymbols(t)
	full := asmframe.Frame{"dst": "4", "vol": "1", "raw": "8", "b": "4"}
	but := func(pointer, size string) asmframe.Frame {
		f := asmframe.Frame{}
		for p, s := range full {
			f[p] = s
		}
		if f[pointer] = size; size == "" {
			delete(f, pointer)
		}
		return f
	}
	for name, c := range map[string]struct {
		function  string
		frame     asmframe.Frame
		why, hint string
	}{
		"complete":                    {"f1", full, "", ""},
		"none":                        {"f1", nil, "it can write behind dst (t_u32 *) and vol (volatile t_u32 *) and raw (void *) and b (t_u8 *)", `"asm_writes": {"f1": {"dst": "1", "vol": "1", "raw": "1", "b": "1"}}`},
		"one is missing":              {"f1", but("vol", ""), "it can write behind vol (volatile t_u32 *), and nothing says how much", `{"dst": "4", "vol": "1", "raw": "8", "b": "4"}`},
		"behind a const pointer":      {"f1", but("src", "1"), "its frame names src, which is no pointer that it can write through", `{"dst": "4", "vol": "1", "raw": "8", "b": "4"}`},
		"no such parameter":           {"f1", but("dest", "1"), "its frame names dest", ""},
		"a size of nothing":           {"f1", but("dst", "n"), "the size of dst names n, which is no integer parameter", `"dst": "1"`},
		"a size that is a pointer":    {"f1", but("dst", "src"), "the size of dst names src, which is no integer parameter", ""},
		"a size behind a const":       {"f1", but("dst", "*src"), "", ""},
		"a size behind void":          {"f1", but("dst", "*raw"), "the size of dst names *raw, which is no pointer to an integer", ""},
		"a wrong size":                {"f1", but("dst", "4 /"), "its frame for dst: size", ""},
		"a pointer in a record":       {"f2", asmframe.Frame{"r": "1", "l": "1", "h": "1"}, "r (rec_t *) leads to a pointer to memory that can be written", "a C model"},
		"a function's address":        {"f3", nil, "cb (cb_t) leads to the address of a function, which the assembly may call", "a C model"},
		"no name":                     {"f4", nil, "it can write behind parameter 1 (t_u32 *), which has no name in the declaration", "a name for each parameter"},
		"no parameters declared":      {"f5", nil, "its declaration does not say what it takes", "a C model"},
		"more parameters":             {"f6", nil, "its declaration does not say what it takes", "a C model"},
		"nothing to write":            {"f7", nil, "", ""},
		"declared in the source file": {"f8", asmframe.Frame{"here": "1"}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := assembly{syms: []string{c.function}, frames: asmframe.Frames{c.function: c.frame}, home: map[string]string{c.function: "tartarus.json"}}
			called, problem := a.called(table)
			if problem == nil {
				if len(called) != 1 {
					t.Fatalf("called %+v", called)
				}
				problem = a.check(table, called[0])
			}
			if c.why == "" {
				if problem != nil {
					t.Errorf("refused: %s", problem.why)
				}
				return
			}
			if problem == nil {
				t.Fatal("no problem")
			}
			d := a.finding("L5-cbmc", "/x", problem)
			if !strings.Contains(d.Message, c.why) || !strings.Contains(d.Hint, c.hint) || d.RuleID != asmFrameRule || d.File != "h.h" || d.Line == 0 {
				t.Errorf("finding %+v, want %q and in the hint %q", d, c.why, c.hint)
			}
		})
	}
	if called, problem := (assembly{syms: []string{"main", "unknown"}}).called(table); len(called) != 0 || problem != nil {
		t.Errorf("a function with a body and one that nobody calls: %+v, %+v", called, problem)
	}
}

// TestAsmFurther: what a frame cannot name.
func TestAsmFurther(t *testing.T) {
	table := asmTestSymbols(t)
	for name, want := range map[string]string{
		"f1 0": "", "f1 3": "", // behind a pointer to numbers there is nothing more
		"f2 0": "a pointer to memory", "f2 1": "a pointer to memory", // a const record holds a pointer that is not
		"f2 2": "a pointer to memory", // the next record of a list
		"f2 3": "", "f2 4": "whose members the program does not show",
		"f3 1": "a pointer to memory", "f3 2": "", "f3 3": "a pointer to memory", "f3 4": "a pointer to memory",
	} {
		f, i, _ := strings.Cut(name, " ")
		typ := table[f].Type.Named["parameters"].Sub[int(i[0]-'0')].Named["type"]
		if typ.ID == "pointer" {
			typ = typ.target()
		}
		if got := table.further(typ, map[string]bool{}); (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestAsmStandIn: the body says what the frame says. That the prover takes it as
// meant is TestAsmFrameProofs (internal/e2e).
func TestAsmStandIn(t *testing.T) {
	table := asmTestSymbols(t)
	a := assembly{syms: []string{"f1", "f6"}, frames: asmframe.Frames{"f1": {"dst": "2 * *src + 1", "raw": "8"}}}
	called, _ := a.called(symbolTable{"f1": table["f1"]})
	got := a.standIn(called[0])
	for _, want := range []string{
		"t_u32 f1(t_u32 * dst, const t_u32 * src, volatile t_u32 * vol, void * raw, t_u8 * b)\n{\n    t_u32 tartarus_answer;\n",
		"tartarus_part = sizeof(*dst);\n    tartarus_fits_dst = tartarus_fits_dst && !__CPROVER_overflow_mult(tartarus_part, (__CPROVER_size_t)2);\n",
		"tartarus_part = tartarus_part * (__CPROVER_size_t)*src;\n",
		"tartarus_part = 1;\n", // bytes behind void
		"if (!(tartarus_fits_dst && tartarus_size_dst == 0)) {\n",
		`"assembly frame: f1 may write 2 * *src + 1 element(s) behind dst, and the object there is smaller"`,
		`"assembly frame: f1 may write 8 bytes behind raw, and the object there is smaller"`,
		"__CPROVER_havoc_slice((void *)dst, tartarus_size_dst);\n    }\n",
		"    return tartarus_answer;\n}\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("without %q:\n%s", want, got)
		}
	}
	if last, first := strings.LastIndex(got, "tartarus_part ="), strings.Index(got, "havoc_slice"); last > first {
		t.Error("a size is worked out after something was written")
	}
	// What writes where no frame can say has a body that fails as soon as it is called.
	a.elsewhere = map[string]string{"f1": "through a table"}
	if got, want := a.standIn(called[0]), "{\n    __CPROVER_assert(0, \"assembly frame: f1 writes through a table, which no frame can say\");\n    __CPROVER_assume(0);\n}\n"; !strings.HasSuffix(got, want) {
		t.Errorf("without %q:\n%s", want, got)
	}
	a.elsewhere = nil
	// The kernel writes nothing behind NULL, whatever the size says.
	a.kernel = map[string]bool{"f1": true}
	for _, want := range []string{"if (dst != 0 && !(", "(src == 0 ? (__CPROVER_size_t)0 : (__CPROVER_size_t)*src)"} {
		if got := a.standIn(called[0]); !strings.Contains(got, want) {
			t.Errorf("a system call without %q:\n%s", want, got)
		}
	}
	for text, want := range map[string]string{"t_u32 (*)[3l]": "t_u32 (*rows)[3]", "void (*)(void *)": "void (*rows)(void *)", "rec_t": "rec_t rows"} {
		if got := (asmParam{text: text}).declare("rows"); got != want {
			t.Errorf("%s is declared as %s", text, got)
		}
	}
	if _, _, ok := splitPretty("void (*(t_u32))(int)"); ok {
		t.Error("a function that gives back a function's address is read")
	}
	if result, params, ok := splitPretty("const t_u8 * (t_u32, void (*)(int, int), t_u32 (*)[3l])"); !ok || result != "const t_u8 *" || !slices.Equal(params, []string{"t_u32", "void (*)(int, int)", "t_u32 (*)[3l]"}) {
		t.Errorf("%q %q", result, params)
	}
}

// TestAsmFrameKey: a frame is part of the proof's key, for the slice's assembly, a
// dependency's and the system calls. The program that the key covers does not hold it.
func TestAsmFrameKey(t *testing.T) {
	dir, dep := t.TempDir(), t.TempDir()
	for d, name := range map[string]string{dir: "s_fill", dep: "d_fill"} {
		if err := os.WriteFile(d+"/f.x86_64.S", []byte("\t.globl\t"+name+"\n"+name+":\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := func(own, theirs string) *contract.Manifest {
		return &contract.Manifest{Name: "s", Sources: []string{"f.x86_64.S"}, AsmWrites: asmframe.Frames{"s_fill": {"dst": own}},
			ResolvedDeps: []contract.ResolvedDep{{Dir: dep, Manifest: &contract.Manifest{Name: "d", Sources: []string{"f.x86_64.S"}, AsmWrites: asmframe.Frames{"d_fill": {"dst": theirs}}}}}}
	}
	base := assemblyOf(dir, m("n", "n"))
	if want := []string{"d_fill", "s_fill", standInVersion, "d_fill writes dst: n", "s_fill writes dst: n"}; !slices.Equal(base.key(), want) {
		t.Errorf("key %q, want %q", base.key(), want)
	}
	if base.homeOf("d_fill") != "tartarus.json of d" || base.homeOf("s_fill") != "tartarus.json" || base.homeOf("t_os_sys_k_read") != seamHome {
		t.Errorf("homes: %v", base.home)
	}
	for name, other := range map[string]*contract.Manifest{"own": m("2", "n"), "a dependency's": m("n", "2")} {
		if slices.Equal(assemblyOf(dir, other).key(), base.key()) {
			t.Errorf("another frame of %s has the same key", name)
		}
	}
	if a := assemblyOf(dir, m("n", "n")); a.elsewhere["t_os_sys_call"] == "" || a.elsewhere["t_os_sys_sig_int"] == "" {
		t.Errorf("no frame can say what these write: %v", a.elsewhere)
	}
	kernel := assemblyOf(dir, m("n", "n"))
	kernel.kernel["s_fill"] = true
	if slices.Equal(kernel.key(), base.key()) {
		t.Error("a system call, which writes nothing behind NULL, has the key of another function")
	}
	if (assembly{}).key() != nil {
		t.Error("a slice without assembly has something in its key")
	}
	wrong := m("n", "n")
	wrong.AsmWrites["d_fill"] = asmframe.Frame{"dst": "1"}
	wrong.AsmWrites["s_gone"] = asmframe.Frame{"dst": "1"}
	found := assemblyOf(dir, wrong).falseEntries("L5-cbmc", wrong)
	if len(found) != 2 || !strings.Contains(found[0].Message, "d_fill") || !strings.Contains(found[1].Message, "s_gone") || found[0].RuleID != asmFrameRule {
		t.Errorf("entries for functions that are not the slice's: %+v", found)
	}
}

// TestSeamFrames: every pointer that the kernel can write through has a size that can
// be read, and no other parameter has one.
func TestSeamFrames(t *testing.T) {
	frames := osgen.Frames()
	for _, f := range osgen.Funcs {
		frame := frames[f.LabelSymbol()]
		if err := frame.Check(); err != nil {
			t.Errorf("%s: %v", f.Decl, err)
		}
		kinds := map[string]int{}
		for _, p := range f.Params {
			kinds[p.Name] = p.Kind
			writable := p.Kind == osgen.ParamPtr && !strings.HasPrefix(p.CType, "const ")
			if (frame[p.Name] != "") != writable {
				t.Errorf("%s: %s (%s) has the size %q", f.Decl, p.Name, p.CType, frame[p.Name])
			}
		}
		for _, p := range frame.Pointers() {
			size, _ := asmframe.Parse(frame[p])
			values, behind := size.Names()
			for _, v := range values {
				if kind, ok := kinds[v]; !ok || kind == osgen.ParamPtr {
					t.Errorf("%s: the size of %s names %s, which is no number", f.Decl, p, v)
				}
			}
			for _, v := range behind {
				if kind, ok := kinds[v]; !ok || kind != osgen.ParamPtr {
					t.Errorf("%s: the size of %s names *%s", f.Decl, p, v)
				}
			}
		}
	}
	if len(frames) < 10 {
		t.Errorf("only %d system calls have a frame", len(frames))
	}
}

// TestFrameWordParameter: word in a size is the size of an address, so a parameter of
// that name may not stand there: the author would mean its value.
func TestFrameWordParameter(t *testing.T) {
	table := asmTestSymbols(t)
	for size, refused := range map[string]bool{"2 * word": true, "4": false} {
		a := assembly{syms: []string{"f1"}, frames: asmframe.Frames{"f1": {"dst": size, "vol": "1", "raw": "8", "b": "4"}}}
		called, _ := a.called(table)
		if problem := a.check(table, called[0]); problem != nil {
			t.Fatalf("%s without such a parameter: %s", size, problem.why)
		}
		for i := range called[0].params {
			if called[0].params[i].name == "src" {
				called[0].params[i].name = "word"
			}
		}
		if problem := a.check(table, called[0]); (problem != nil) != refused || refused && !strings.Contains(problem.why, "a parameter has this name") {
			t.Errorf("%s: %+v", size, problem)
		}
	}
}

// TestStandInVersion: a stored proof is found by standInVersion and the frames, before
// anybody makes a stand-in or looks at a frame. So a change of what the gate makes from
// the same frame, or of what it refuses, has to raise the number. The digest is over
// every declaration of the two files, except those that only write a message.
func TestStandInVersion(t *testing.T) {
	const version, digest = "stand-ins 2", "c1bac6b64bdf6b6b"
	raw, err := os.ReadFile("closure_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	words := []string{"assembly.finding", "assembly.homeOf", "assembly.entry", "assembly.falseEntries", "const:seamHome", "const:asmFrameRule", "locateFrameFailures", "framePropertyWords"}
	h := sha256.New()
	n := 0
	for _, m := range regexp.MustCompile(`\{"id":"([^"]+)","file":"internal/(?:gates|asmframe)/asmframe\.go","sha256":"([0-9a-f]+)"\}`).FindAllStringSubmatch(string(raw), -1) {
		if name := strings.TrimPrefix(m[1], "internal/gates."); !slices.Contains(words, name) {
			fmt.Fprintln(h, m[1], m[2])
			n++
		}
	}
	if n < 30 {
		t.Fatalf("only %d declarations of the stand-ins in closure_gen.json", n)
	}
	if got := hex.EncodeToString(h.Sum(nil))[:16]; got != digest || standInVersion != version {
		t.Errorf("the code that makes the stand-ins changed (%q, %s). When the same frame now gives another body, or another answer of the check, raise standInVersion, or stored proofs stay valid that nobody made with it. Then write both into this test", standInVersion, got)
	}
}
