package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestFramedDecl (CP 9.14a): the wrapper that asks the machine about a frame is made
// from the function's declaration. One that the gate cannot read, or cannot ask
// about, is named with its reason, never passed over.
func TestFramedDecl(t *testing.T) {
	for name, c := range map[string]struct{ header, pointer, result, params, not string }{
		"one line":                {"void t_a(unsigned char *dst, size_t n);", "dst", "void", "unsigned char *dst|size_t n", ""},
		"on several lines":        {"#endif\nextern int\nt_a(unsigned char *dst,\n    size_t n);", "dst", "int", "unsigned char *dst|size_t n", ""},
		"a pointer as the result": {"int x;\nchar *t_a(char *dst);", "dst", "char *", "char *dst", ""},
		"an array":                {"void t_a(u32 out[4]);", "out", "void", "u32 out[4]", ""},
		"after another function":  {"int t_b(void);\n\nvoid t_a(u32 *out);", "out", "void", "u32 *out", ""},
		"one volatile of two":     {"void t_a(volatile u32 *at, u32 *out);", "out", "void", "volatile u32 *at|u32 *out", ""},
		"volatile only":           {"void t_a(volatile u32 *out);", "out", "", "", "volatile pointers only"},
		"not declared":            {"void t_ab(u32 *out);", "out", "", "", "does not declare it"},
		"no such parameter":       {"void t_a(u32 *in);", "out", "", "", "no parameter out"},
		"a type without a name":   {"void t_a(u32 *);", "out", "", "", "does not name every parameter"},
		"any number of them":      {"void t_a(u32 *out, ...);", "out", "", "", "does not name every parameter"},
	} {
		t.Run(name, func(t *testing.T) {
			f := framedDecl(c.header, "t_a", asmframe.Frame{c.pointer: "1"})
			if c.not != "" {
				if !strings.Contains(f.not, c.not) {
					t.Fatalf("got %q, want %q", f.not, c.not)
				}
				return
			}
			var params []string
			for _, p := range f.params {
				params = append(params, p.text)
			}
			if got := strings.Join(params, "|"); f.not != "" || f.result != c.result || got != c.params {
				t.Errorf("got %q, %q, %q", f.not, f.result, got)
			}
		})
	}
}

// TestFramedDefines: the calls go to the wrappers, except in the C file that defines
// the function for a lane without the assembly.
func TestFramedDefines(t *testing.T) {
	wrapped := []string{"t_a", "t_b"}
	for body, want := range map[string]string{
		"int f(void)\n{\n    return t_a(1);\n}\n":                    "#define t_a t_framed_t_a\n#define t_b t_framed_t_b\n",
		"int t_a(int x)\n{\n    return x;\n}\n":                      "#define t_b t_framed_t_b\n",
		"/* int t_a(int x) { */\nint t_a(int x);\nint g(void) { }\n": "#define t_a t_framed_t_a\n#define t_b t_framed_t_b\n",
	} {
		if got := framedDefines(body, wrapped); got != want {
			t.Errorf("%s\ngot  %q\nwant %q", body, got, want)
		}
	}
}

// TestFramesSecondRun: what the gate makes of the run in which each assembly function
// has memory of its own: nothing that this run finds is lost, and a pointer that it
// cannot ask about is named, also beside one that it asked about.
func TestFramesSecondRun(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"x.h":        "#ifndef X_H\n#define X_H\nvoid t_x(t_u32 *dst, volatile t_u32 *flag);\n#endif\n",
		"x.c":        "#include \"x.h\"\n",
		"test_x.c":   "#include \"x.h\"\nint main(void)\n{\n    return 0;\n}\n",
		"x.x86_64.S": "\t.globl\tt_x\nt_x:\n\tret\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := &contract.Manifest{Name: "x", Env: "freestanding", Header: "x.h", Sources: []string{"x.c", "x.x86_64.S"}, Tests: []string{"test_x.c"},
		AsmWrites: asmframe.Frames{"t_x": {"dst": "1", "flag": "2"}}}
	const gate = "L4-gcc-O2"
	for name, c := range map[string]struct {
		status string
		diags  []diag.Diagnostic
		lines  []string
		none   bool
		want   string
		says   []string
	}{
		"kept": {status: diag.StatusPass, lines: []string{"T_DIFF:tartarus_frame_0=0x1", "T_DIFF:tartarus_frame_0=0x2"}, want: diag.StatusPass,
			says: []string{"frames that the tests kept to: t_x behind dst", "frame not tested: t_x: behind flag, which is volatile"}},
		"a write outside":                 {status: diag.StatusPass, lines: []string{"T_DIFF:tartarus_frame_0=0x4"}, want: diag.StatusFail, says: []string{"t_x writes outside its frame"}},
		"a test fails":                    {status: diag.StatusFail, want: diag.StatusFail, says: []string{"they fail when each assembly function"}},
		"a finding on a gate that passes": {status: diag.StatusPass, diags: []diag.Diagnostic{{Gate: gate, Message: "something else"}}, want: diag.StatusFail, says: []string{"something else"}},
		"no second run":                   {none: true, want: diag.StatusFail, says: []string{"did not run a second time"}},
	} {
		t.Run(name, func(t *testing.T) {
			v := withFrames(invocationArgs{sliceDir: dir, m: m}, VerifyInvocation{Gates: []diag.GateResult{{Name: gate, Status: diag.StatusPass}}},
				func(string, *contract.Manifest, gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
					if c.none {
						return nil, nil, nil
					}
					return []diag.GateResult{{Name: gate, Status: c.status}}, c.diags, []TraceResult{{Gate: gate, DiffLines: c.lines}}
				})
			said := strings.Join(v.Gates[0].Notes, "\n")
			for _, d := range v.Diags {
				said += "\n" + d.RuleID + " " + d.Message
			}
			if v.Gates[0].Status != c.want || (c.want == diag.StatusFail) != strings.Contains(said, framePassRule) {
				t.Errorf("%s: %s", v.Gates[0].Status, said)
			}
			for _, want := range c.says {
				if !strings.Contains(said, want) {
					t.Errorf("without %q:\n%s", want, said)
				}
			}
		})
	}
}
