package gates

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestLintFaultIsAFinding (CP 9.13f): a tartarus-lint run that crashed, timed
// out or refused its arguments is a finding, never a clean slice.
func TestLintFaultIsAFinding(t *testing.T) {
	for _, tc := range []struct {
		name string
		res  cmdResult
		want string // "" = no fault
	}{
		{"clean", cmdResult{ExitCode: 0, Stdout: "[]\n"}, ""},
		{"findings", cmdResult{ExitCode: 1, Stdout: "[{}]\n"}, ""},
		{"crash", cmdResult{ExitCode: -1, Signaled: true, SignalName: "segmentation fault", Stderr: "PLEASE submit a bug report"}, "crashed (segmentation fault)"},
		{"shell crash", cmdResult{ExitCode: 139}, "exit code 139"},
		{"timeout", cmdResult{ExitCode: -1, TimedOut: true}, "timed out"},
		{"usage", cmdResult{ExitCode: 2, Stderr: "Unknown command line argument"}, "Unknown command line argument"},
		{"silent", cmdResult{ExitCode: 0}, "printed no result"},
		{"not started", cmdResult{ExitCode: -1}, "exit code -1"},
	} {
		d := lintFault("L1-tartarus-lint", tc.res)
		if tc.want == "" {
			if d != nil {
				t.Errorf("%s: finding %q on a finished run", tc.name, d.Message)
			}
			continue
		}
		if d == nil || d.RuleID != "T-LINT-ERROR" || d.Severity != "error" || !strings.Contains(d.Message, tc.want) || d.Hint == "" {
			t.Errorf("%s: finding %+v, want T-LINT-ERROR with %q and a hint", tc.name, d, tc.want)
		}
	}
}

// TestBareRuntimeHint (CP 9.13f): an undefined C++ function with a runtime
// name gets the hint about extern "C", an undefined C function does not.
func TestBareRuntimeHint(t *testing.T) {
	const wrap = `extern "C" { #include "tartarus.h" }`
	for _, tc := range []struct {
		name, stderr string
		hint         bool
	}{
		{"C++ name", "/usr/bin/ld: a.o: in function `main': a.cpp:3: undefined reference to `t_assert(int)'\n", true},
		{"C++ name, two parameters", "undefined reference to `t_emit_u32(char const*, unsigned int)'", true},
		{"C++ name after another", "undefined reference to `t_other(int)'\nundefined reference to `t_clz_u32(unsigned int)'", true},
		{"a C++ function of the slice", "undefined reference to `t_other(int)'", false},
		{"C name", "undefined reference to `t_assert'", false},
		{"member of a class", "undefined reference to `Pool::t_get(int)'", false},
		{"compile error", "a.cpp:1:1: error: expected unqualified-id", false},
	} {
		ds := buildDiags("L4-gcc-O2", "g++", "T-L4-GCC-O2-COMPILE", cmdResult{ExitCode: 1, Stderr: tc.stderr})
		if len(ds) == 0 {
			t.Fatalf("%s: no finding", tc.name)
		}
		if got := strings.Contains(ds[len(ds)-1].Hint, wrap); got != tc.hint {
			t.Errorf("%s: hint %q, want the extern \"C\" hint = %v", tc.name, ds[len(ds)-1].Hint, tc.hint)
		}
	}
}

// TestLintFaultFailsTheGate (CP 9.13f): the gate itself fails when the
// tartarus-lint on PATH crashes, prints nothing or refuses its arguments, and
// the checks that do not read its output still report.
func TestLintFaultFailsTheGate(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"s.h": "t_u32 s_one(void);\n", "s.c": "#include \"tartarus_u64opt.h\"\n", "formal_s.c": "/* a\n * b */\n#include <stdint.h>\n#include </usr/include/fenv.h>\n#include \"../../usr/include/wchar.h\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := &contract.Manifest{Name: "s", Header: "s.h", Sources: []string{"s.c"}, FormalHarnesses: []string{"formal_s.c"}, Compliance: contract.CompliancePortable, Triage: "tartarus_core"}
	path := os.Getenv("PATH")
	for _, tc := range []struct{ name, script, want string }{
		{"crash", "kill -KILL $$", "crashed"},
		{"silent", "exit 0", "printed no result"},
		{"usage", "echo unknown flag >&2; exit 2", "unknown flag"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools := t.TempDir()
			if err := os.WriteFile(filepath.Join(tools, "tartarus-lint"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tools+string(os.PathListSeparator)+path)
			out := layer1Gate("L1-tartarus-lint", dir, m, func(a *account) verdict {
				return runL1TartarusLint(context.Background(), a, m, nil, "", []string{filepath.Join(dir, "s.c")}, false)
			})
			has := func(rule, text string) bool {
				return slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool { return d.RuleID == rule && strings.Contains(d.Message, text) })
			}
			if out.Gate.Status != diag.StatusFail || !has("T-LINT-ERROR", tc.want) {
				t.Errorf("gate %s, findings %+v; want T-LINT-ERROR with %q", out.Gate.Status, out.Diags, tc.want)
			}
			if !has("T-L1-TIER0-U64OPT", "") || !has("T-L1-C89-HEADER", "<stdint.h>") || !has("T-L1-C89-HEADER", "fenv.h") || !has("T-L1-C89-HEADER", "wchar.h") {
				t.Errorf("the fault hides the findings of the other checks: %+v", out.Diags)
			}
		})
	}
}

// TestLaterHeadersMatchLint (CP 9.13f): the host's list of headers a later C
// added is the lint's.
func TestLaterHeadersMatchLint(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "tools", "tartarus-lint", "src", "checks_misra25.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(raw), "kLaterHeaders[] = {")
	table, _, _ = strings.Cut(table, "\n};")
	rows := regexp.MustCompile(`(?m)^    \{"([a-z0-9]+\.h)", "C`).FindAllStringSubmatch(table, -1)
	for _, row := range rows {
		if !laterHeaders[row[1]] {
			t.Errorf("laterHeaders has no %s", row[1])
		}
	}
	if len(rows) == 0 || len(rows) != len(laterHeaders) {
		t.Errorf("the lint has %d later headers, the host %d", len(rows), len(laterHeaders))
	}
}

// TestLoweredFacts (CP 9.13f): the analyzers are told that t_assert_fail does
// not return for exported text only, never for a slice's own source.
func TestLoweredFacts(t *testing.T) {
	tools, log := t.TempDir(), filepath.Join(t.TempDir(), "args")
	for _, tool := range []string{"cppcheck", "clang-tidy-20"} {
		script := "#!/bin/sh\nfor a in \"$@\"; do echo \"$a\"; done >> " + log + "\n"
		if err := os.WriteFile(filepath.Join(tools, tool), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	m := &contract.Manifest{Name: "s", Header: "s.h", Compliance: contract.CompliancePortable}
	for _, lowered := range []bool{false, true} {
		ctx := context.Background()
		if lowered {
			ctx = withLoweredAsserts(ctx)
		}
		_ = os.Remove(log)
		a := newAccount("", dir, gatePlan{})
		runL1ClangTidy(ctx, a, m, nil, "", []string{"s.c"})
		runL1Cppcheck(ctx, a, m, []string{"s.c"})
		raw, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), "tartarus_facts.h") && strings.Contains(string(raw), "--library="); got != lowered {
			t.Errorf("lowered %v: the facts are given = %v\n%s", lowered, got, raw)
		}
		if !lowered && strings.Contains(string(raw), "tartarus_facts.h") {
			t.Errorf("a slice's own source gets the clang-tidy fact:\n%s", raw)
		}
		if !strings.Contains(string(raw), "--header-filter=^(/workspace/src|"+regexp.QuoteMeta(dir)+")/.*") {
			t.Errorf("clang-tidy does not report in the headers of %s:\n%s", dir, raw)
		}
	}
}
