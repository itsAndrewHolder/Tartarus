package gates

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestEvaluateLLVMCovSummary(t *testing.T) {
	passJSON := `{
  "data": [{
    "files": [{"filename": "/workspace/src/foo.c", "summary": {"lines": {"count": 40, "covered": 37, "percent": 92.5}}}],
    "totals": {
      "functions": {"count": 5, "covered": 5, "percent": 100.0},
      "lines": {"count": 40, "covered": 37, "percent": 92.5}
    }
  }]
}`
	metrics, diags, err := evaluateLLVMCovSummary("L4-coverage", []byte(passJSON))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected 0 diags, got %+v", diags)
	}
	if metrics.FunctionsCovered != 5 || metrics.LinesPercent != 92.5 {
		t.Fatalf("unexpected metrics: %+v", metrics)
	}

	lowFnJSON := `{
  "data": [{
    "files": [{"filename": "/workspace/src/foo.c", "summary": {"lines": {"count": 40, "covered": 36, "percent": 90.0}}}],
    "totals": {
      "functions": {"count": 5, "covered": 4, "percent": 80.0},
      "lines": {"count": 40, "covered": 36, "percent": 90.0}
    }
  }]
}`
	_, fnDiags, err := evaluateLLVMCovSummary("L4-coverage", []byte(lowFnJSON))
	if err != nil || len(fnDiags) != 1 || fnDiags[0].RuleID != "T-L4-COVERAGE-FN" {
		t.Fatalf("expected T-L4-COVERAGE-FN, got err=%v diags=%+v", err, fnDiags)
	}

	lowLineJSON := `{
  "data": [{
    "files": [{"filename": "/workspace/src/foo.c", "summary": {"lines": {"count": 100, "covered": 84, "percent": 84.0}}}],
    "totals": {
      "functions": {"count": 5, "covered": 5, "percent": 100.0},
      "lines": {"count": 100, "covered": 84, "percent": 84.0}
    }
  }]
}`
	_, lnDiags, err := evaluateLLVMCovSummary("L4-coverage", []byte(lowLineJSON))
	if err != nil || len(lnDiags) != 1 || lnDiags[0].RuleID != "T-L4-COVERAGE-LINE" {
		t.Fatalf("expected T-L4-COVERAGE-LINE, got err=%v diags=%+v", err, lnDiags)
	}
	if !strings.Contains(lnDiags[0].Message, "foo.c (84.0%)") {
		t.Fatalf("expected low-coverage file detail in message, got %q", lnDiags[0].Message)
	}

	emptyJSON := `{"data": [{"files": [], "totals": {"functions": {"count": 0, "covered": 0, "percent": 0}, "lines": {"count": 0, "covered": 0, "percent": 0}}}]}`
	_, emptyDiags, err := evaluateLLVMCovSummary("L4-coverage", []byte(emptyJSON))
	if err != nil || len(emptyDiags) != 1 || emptyDiags[0].RuleID != "T-L4-COVERAGE-EMPTY" {
		t.Fatalf("expected T-L4-COVERAGE-EMPTY, got err=%v diags=%+v", err, emptyDiags)
	}

	if _, _, err := evaluateLLVMCovSummary("L4-coverage", []byte("{bad")); err == nil {
		t.Fatalf("expected error on invalid JSON")
	}
}

// TestHeaderLinesDoNotLiftTheSource (CP 9.13i): the lines of a header count, but
// do not make up for a source below the limit.
func TestHeaderLinesDoNotLiftTheSource(t *testing.T) {
	const report = `{"data": [{"files": [
  {"filename": "/s/a.c", "summary": {"lines": {"count": 20, "covered": %d, "percent": 80}}},
  {"filename": "/s/a_impl.h", "summary": {"lines": {"count": 40, "covered": %d, "percent": 100}}}],
  "totals": {"functions": {"count": 4, "covered": 4, "percent": 100}, "lines": {"count": 60, "covered": %d, "percent": %.1f}}}]}`
	for _, tc := range []struct{ source, header, findings int }{{16, 40, 1}, {20, 40, 0}, {20, 20, 1}} {
		all := tc.source + tc.header
		_, diags, err := evaluateLLVMCovSummary("L4-coverage", fmt.Appendf(nil, report, tc.source, tc.header, all, 100*float64(all)/60), "/s/a.c")
		if err != nil || len(diags) != tc.findings {
			t.Errorf("%+v: %v %+v", tc, err, diags)
		}
	}
}

func TestExtractUncoveredFunctions(t *testing.T) {
	fullJSON := `{
  "data": [{
    "functions": [
      {"name": "fn_covered", "count": 4},
      {"name": "fn_dead", "count": 0},
      {"name": "fn_also_dead", "count": 0},
      {"name": "a.c:fn_shared", "count": 3, "filenames": ["/workspace/src/t_demo.h"]},
      {"name": "b.c:fn_shared", "count": 0, "filenames": ["/workspace/src/t_demo.h"]},
      {"name": "fn_of_the_runtime", "count": 0, "filenames": ["/opt/tartarus/include/tartarus.h"]}
    ]
  }]
}`
	got := extractUncoveredFunctions([]byte(fullJSON), []string{"/workspace/src/t_demo.c", "/workspace/src/t_demo.h"})
	if len(got) != 2 || got[0] != "fn_dead" || got[1] != "fn_also_dead" {
		t.Fatalf("unexpected uncovered functions: %v", got)
	}
}

// TestL4AsanUBSanFloatFlags (CP 8.10, Dir 4.15) pins that L4-asan-ubsan
// enables float-divide-by-zero explicitly (alongside float-cast-overflow from
// -fsanitize=undefined) for every slice, core/t_f64 included (CP 8.11b: no
// manifest-name exception).
func TestL4AsanUBSanFloatFlags(t *testing.T) {
	check := func(gate string, args []string, want string) {
		t.Helper()
		var flags []string
		for _, arg := range args {
			if strings.HasPrefix(arg, "-fsanitize=") {
				flags = append(flags, arg)
			}
		}
		if len(flags) != 1 || flags[0] != want {
			t.Errorf("%s sanitizer flags = %v, want only %s", gate, flags, want)
		}
	}
	const normal = "-fsanitize=address,undefined,unsigned-integer-overflow,float-divide-by-zero"
	for _, tc := range []struct {
		m    *contract.Manifest
		want string
	}{
		{nil, normal},
		{&contract.Manifest{Name: "t_rtmath"}, normal},
		{&contract.Manifest{Name: "t_f64"}, normal},
	} {
		found := false
		for _, p := range layer4ProfilesFor(tc.m) {
			if p.Gate == "L4-asan-ubsan" {
				found = true
				check(p.Gate, p.CompileArgs, tc.want)
			}
		}
		if !found {
			t.Fatal("L4-asan-ubsan profile not found")
		}
	}
	check("L4-tsan", tsanArgsFor(&contract.Manifest{Concurrency: "concurrent"}), "-fsanitize=thread")
}

// winMSVCMixedStderr is clang-20's real output (CP 8.11c capture) for a file
// that includes <unistd.h> under --target=x86_64-pc-windows-msvc with the
// mingw-w64 headers and also has its own sign-conversion error.
const winMSVCMixedStderr = `In file included from mixed.c:1:
In file included from /usr/x86_64-w64-mingw32/include/unistd.h:11:
/usr/x86_64-w64-mingw32/include/process.h:36:40: error: expected ';' after top level declarator
   36 |   _CRTIMP void __cdecl _endthread(void) __MINGW_ATTRIB_NORETURN;
      |                                        ^
/usr/x86_64-w64-mingw32/include/process.h:38:54: error: expected ';' after top level declarator
/usr/x86_64-w64-mingw32/include/process.h:42:47: error: expected ';' after top level declarator
/usr/x86_64-w64-mingw32/include/process.h:43:48: error: expected ';' after top level declarator
/usr/x86_64-w64-mingw32/include/process.h:50:26: error: expected ';' after top level declarator
mixed.c:3:34: error: implicit conversion changes signedness: 'long' to 'unsigned int' [-Werror,-Wsign-conversion]
    3 | int f(long x) { unsigned int u = x; return (int)u; }
      |                              ~   ^
6 errors generated.
`

// TestWinMSVCDiagnosticsKeepsSliceErrors pins CP 8.11c: a mingw header
// diagnostic is dropped and counted, never the slice's own diagnostic printed
// beside it (before 8.11c the whole failure was dropped).
func TestWinMSVCDiagnosticsKeepsSliceErrors(t *testing.T) {
	mingwOnly := strings.Replace(winMSVCMixedStderr,
		"mixed.c:3:34: error: implicit conversion changes signedness: 'long' to 'unsigned int' [-Werror,-Wsign-conversion]\n", "", 1)
	dotdot := "/usr/x86_64-w64-mingw32/include/../../../workspace/src/x.c"
	cases := []struct {
		name        string
		stderr      string
		wantDropped int
		want        []string // File|Severity of each kept diagnostic, in order
		wantWhole   bool
	}{
		{"mixed keeps the slice error", winMSVCMixedStderr, 5, []string{"mixed.c|error"}, false},
		{"mingw only passes", mingwOnly, 5, nil, false},
		{"slice error quoting a mingw path is kept",
			"mixed.c:3:5: error: 'x' redeclared, first declared in /usr/x86_64-w64-mingw32/include/process.h\n", 0,
			[]string{"mixed.c|error"}, false},
		{"slice warning beside mingw errors is kept",
			mingwOnly + "mixed.c:2:1: warning: unused function 'g' [-Wunused-function]\n", 5,
			[]string{"mixed.c|warning"}, false},
		{"fatal error in a mingw header is kept",
			"/usr/x86_64-w64-mingw32/include/foo.h:1:10: fatal error: 'bar.h' file not found\n", 0,
			[]string{"/usr/x86_64-w64-mingw32/include/foo.h|error"}, false},
		{"fatal error with extra spacing is kept",
			"/usr/x86_64-w64-mingw32/include/foo.h:1:10:  fatal error: 'bar.h' file not found\n", 0,
			[]string{"/usr/x86_64-w64-mingw32/include/foo.h|error"}, false},
		{"dot-dot path is kept", dotdot + ":2:1: error: boom\n", 0, []string{dotdot + "|error"}, false},
		{"unlocated driver error beside mingw drops is kept",
			mingwOnly + "clang-20: error: unknown argument: '-fbogus'\n", 5, []string{"slice.c|error"}, false},
		{"unlocated error beside a slice error is kept too",
			winMSVCMixedStderr + "fatal error: too many errors emitted, stopping now [-ferror-limit=]\n", 5,
			[]string{"mixed.c|error", "slice.c|error"}, false},
		{"source excerpt mentioning error: is not an error",
			mingwOnly + "   12 | fprintf(stderr, \"error: %d\", e);\n", 5, nil, false},
		{"no located diagnostic fails whole", "Segmentation fault\n", 0, []string{"slice.c|error"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kept, dropped := winMSVCDiagnostics("L4-win-llp64", "slice.c", c.stderr)
			var got []string
			for _, d := range kept {
				if d.RuleID != "T-L4-WIN-LLP64" || d.Gate != "L4-win-llp64" {
					t.Fatalf("kept diagnostic %+v: want gate L4-win-llp64, RuleID T-L4-WIN-LLP64", d)
				}
				got = append(got, d.File+"|"+d.Severity)
			}
			if dropped != c.wantDropped || strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("kept=%v dropped=%d, want kept=%v dropped=%d", got, dropped, c.want, c.wantDropped)
			}
			whole := len(kept) == 1 && kept[0].Line == 0 && kept[0].Message == strings.TrimSpace(c.stderr)
			if whole != c.wantWhole {
				t.Fatalf("whole-stderr failure = %v, want %v: %+v", whole, c.wantWhole, kept)
			}
		})
	}
}

// TestWinMSVCSummaryNamesDrops pins the gate summary's drop count.
func TestWinMSVCSummaryNamesDrops(t *testing.T) {
	if got := winMSVCSummary("mingw-w64 + clang-msvc", 5); got != "mingw-w64 + clang-msvc; 5 mingw header diagnostic(s) dropped" {
		t.Fatalf("summary = %q", got)
	}
	if got := winMSVCSummary("mingw-w64 + clang-msvc", 0); got != "mingw-w64 + clang-msvc" {
		t.Fatalf("summary with no drops = %q", got)
	}
}

// TestWinMSVCSyntaxArgs pins the clang-msvc command: the MSVC target, -Werror,
// the mingw headers as system headers, and an error limit above clang's
// default of 20, so mingw header errors cannot hide the slice's own.
func TestWinMSVCSyntaxArgs(t *testing.T) {
	m := &contract.Manifest{Name: "t_x"}
	args := winMSVCSyntaxArgs(m, "/workspace/src", []string{"-I/dep"}, "", "/workspace/src/t_x.c")
	joined := " " + strings.Join(args, " ") + " "
	for _, want := range []string{" --target=x86_64-pc-windows-msvc ", " " + fpContractOff + " ", " -Werror ", " -I/dep ",
		" -isystem /usr/x86_64-w64-mingw32/include ", " -fsyntax-only /workspace/src/t_x.c "} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q lack %q", args, want)
		}
	}
	if strings.Contains(joined, " -idirafter ") {
		t.Fatalf("C89 args %q must not include -idirafter compat dir", args)
	}
	c11Args := winMSVCSyntaxArgs(m, "/workspace/src", []string{"-I/dep"}, "/tmp/c11compat", "/workspace/src/t_x.c")
	if !strings.Contains(" "+strings.Join(c11Args, " ")+" ", " -idirafter /tmp/c11compat ") {
		t.Fatalf("C11 args %q lack -idirafter /tmp/c11compat", c11Args)
	}
	limits := 0
	for _, a := range args {
		if strings.HasPrefix(a, "-ferror-limit=") {
			limits++
			n, err := strconv.Atoi(strings.TrimPrefix(a, "-ferror-limit="))
			if err != nil || n < 100 {
				t.Fatalf("error limit %q: want a number >= 100", a)
			}
		}
	}
	if limits != 1 {
		t.Fatalf("args %q: want exactly one -ferror-limit", args)
	}
}
