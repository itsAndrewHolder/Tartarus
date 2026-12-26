package gates

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

func TestCbmcCxx(t *testing.T) {
	t.Run("std_flags", func(t *testing.T) {
		cases := []struct {
			compliance string
			wantFlag   string
		}{
			{contract.ComplianceCxx17Strict, "--cpp11"},
			{contract.ComplianceCxx20Strict, "--cpp11"},
			{contract.ComplianceCxx23Strict, "--cpp11"},
			{contract.ComplianceGnuxx17Linux, "--gcc --cpp11"},
			{contract.ComplianceGnuxx20Linux, "--gcc --cpp11"},
			{contract.ComplianceGnuxx23Linux, "--gcc --cpp11"},
			{contract.ComplianceGNU11Linux, "--gcc --c11"},
			{contract.ComplianceGNU11Kernel, "--gcc --c11"},
			{contract.CompliancePortable, "--c89"},
		}
		for _, tc := range cases {
			m := &contract.Manifest{SchemaVersion: 2, Compliance: tc.compliance}
			got := cbmcStdLabel(cbmcStdArgs(m))
			if got != tc.wantFlag {
				t.Errorf("compliance %s: cbmcStdLabel = %q, want %q", tc.compliance, got, tc.wantFlag)
			}
		}
	})

	t.Run("classify_pass_cpp11_and_gcc", func(t *testing.T) {
		out := "CBMC version 6.6.0\n** 0 of 3 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 0, out, "/slice", "--cpp11", 4, false)
		if st != statusRan || !strings.Contains(sum, "--cpp11") || len(diags) != 0 {
			t.Fatalf("got (%s, %q, %d diags), want pass with --cpp11", st, sum, len(diags))
		}
		stG, sumG, diagsG := classifyCBMCOutput("L5-cbmc", 0, out, "/slice", "--gcc --c11", 4, false)
		if stG != statusRan || !strings.Contains(sumG, "--gcc") || len(diagsG) != 0 {
			t.Fatalf("got (%s, %q, %d diags), want pass with --gcc", stG, sumG, len(diagsG))
		}
	})

	t.Run("classify_assert_fail_with_file_line", func(t *testing.T) {
		out := strings.Join([]string{
			"** Results:",
			"/slice/formal_cbmc_cxx.cpp function main",
			"[main.assertion.1] line 9 c->value() == 99U: FAILURE",
			"** 1 of 10 failed (2 iterations)",
			"VERIFICATION FAILED",
		}, "\n")
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 10, out, "/slice", "--cpp11", 4, false)
		if st != diag.StatusFail {
			t.Fatalf("status = %s, want fail", st)
		}
		if !strings.Contains(sum, "--cpp11") {
			t.Fatalf("summary = %q, want --cpp11", sum)
		}
		if len(diags) != 1 {
			t.Fatalf("len(diags) = %d, want 1", len(diags))
		}
		if diags[0].File != "formal_cbmc_cxx.cpp" || diags[0].Line != 9 {
			t.Fatalf("location = %s:%d, want formal_cbmc_cxx.cpp:9", diags[0].File, diags[0].Line)
		}
		if diags[0].RuleID != "T-L5-CBMC" {
			t.Fatalf("rule = %s, want T-L5-CBMC", diags[0].RuleID)
		}
	})

	// Two functions of one name, one of them static, share a header (CP 9.13l).
	t.Run("classify_failure_in_another_file", func(t *testing.T) {
		out := "** Results:\n/slice/a.c function s_at\n[s_at.assertion.1] line 1 x: SUCCESS\n" +
			"[s_at.array_bounds.1] file /slice/b.c line 3 array 'table' upper bound in table[i$link1]: FAILURE\n" +
			"** 1 of 2 failed (2 iterations)\nVERIFICATION FAILED\n"
		st, _, diags := classifyCBMCOutput("L5-cbmc", 10, out, "/slice", "--c89", 4, true)
		if st != diag.StatusFail || len(diags) != 1 || diags[0].File != "b.c" || diags[0].Line != 3 {
			t.Fatalf("%s: %+v, want one finding at b.c:3", st, diags)
		}
	})

	t.Run("classify_parse_error_honest_skip", func(t *testing.T) {
		out := strings.Join([]string{
			"CBMC version 6.6.0 (cbmc-6.6.0) 64-bit x86_64 linux",
			"file /usr/include/c++/14/type_traits line 92: parse error before 'constexpr operator value_type ('",
			"PARSING ERROR",
		}, "\n")
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 6, out, "/slice", "--cpp11", 4, false)
		if st != diag.StatusSkipped {
			t.Fatalf("status = %s, want skipped", st)
		}
		if len(diags) != 0 {
			t.Fatalf("expected 0 diagnostics on skip, got %d", len(diags))
		}
		for _, want := range []string{"--cpp11", "/usr/include/c++/14/type_traits:92", "constexpr operator value_type", "raw:"} {
			if !strings.Contains(sum, want) {
				t.Errorf("skip summary %q missing %q", sum, want)
			}
		}
	})

	t.Run("classify_invariant_violation_honest_skip", func(t *testing.T) {
		out := strings.Join([]string{
			"--- begin invariant violation report ---",
			"Invariant check failed",
			"File: ../src/cpp/cpp_typecheck_expr.cpp:1422 function: typecheck_expr_main",
			"Condition: false",
			"Reason: unsupported C++ expression",
			"--- end invariant violation report ---",
		}, "\n")
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 6, out, "/slice", "--cpp11", 4, false)
		if st != diag.StatusSkipped {
			t.Fatalf("status = %s, want skipped", st)
		}
		if len(diags) != 0 {
			t.Fatalf("expected 0 diagnostics on skip, got %d", len(diags))
		}
		for _, want := range []string{"--cpp11", "cpp_typecheck_expr.cpp:1422", "unsupported C++ expression", "raw:"} {
			if !strings.Contains(sum, want) {
				t.Errorf("skip summary %q missing %q", sum, want)
			}
		}
	})

	t.Run("classify_exit0_no_verdict_not_pass", func(t *testing.T) {
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 0, "CBMC version 6.6.0\n", "/slice", "--cpp11", 4, false)
		if st != diag.StatusFail || !strings.Contains(sum, "no verdict") || len(diags) != 1 {
			t.Fatalf("got (%s, %q, %d diags), want fail with no verdict", st, sum, len(diags))
		}
	})

	t.Run("classify_cli_unsupported_option_not_skip", func(t *testing.T) {
		st, _, diags := classifyCBMCOutput("L5-cbmc", 1, "cbmc: unsupported option --bogus\n", "/slice", "--cpp11", 4, false)
		if st != diag.StatusFail || len(diags) != 1 {
			t.Fatalf("got (%s, %d diags), want fail for CLI option error", st, len(diags))
		}
	})

	t.Run("classify_tier0_frontend_is_fail", func(t *testing.T) {
		// CP 8.11d: a Tier 0 slice that CBMC cannot read fails; the same
		// output in any other tier stays an honest skip.
		out := "file /workspace/src/t_x.c line 6 function f: syntax error before 'x'\nPARSING ERROR\n"
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 6, out, "/workspace/src", "--c89", 4, true)
		if st != diag.StatusFail || len(diags) != 1 || diags[0].RuleID != "T-L5-CBMC-FRONTEND" {
			t.Fatalf("tier0: got (%s, %q, %+v), want fail with T-L5-CBMC-FRONTEND", st, sum, diags)
		}
		if !strings.HasPrefix(sum, "front-end failure (--c89: ") || strings.Contains(sum, "skipped") {
			t.Errorf("tier0 summary %q: want front-end failure naming the standard, no skip", sum)
		}
		if !strings.Contains(diags[0].Message, "t_x.c:6") {
			t.Errorf("tier0 message %q: want the location t_x.c:6", diags[0].Message)
		}
		if doc, ok := diag.LookupRule("T-L5-CBMC-FRONTEND"); !ok || doc.ID != "T-L5-CBMC-FRONTEND" {
			t.Errorf("T-L5-CBMC-FRONTEND is not in the rule registry")
		}
		st, _, diags = classifyCBMCOutput("L5-cbmc", 6, out, "/workspace/src", "--c89", 4, false)
		if st != diag.StatusSkipped || len(diags) != 0 {
			t.Fatalf("other tiers: got (%s, %d diags), want skipped", st, len(diags))
		}
	})

	t.Run("tier0_manifest", func(t *testing.T) {
		for _, c := range []struct {
			m    *contract.Manifest
			want bool
		}{
			{nil, true},
			{&contract.Manifest{}, true},
			{&contract.Manifest{Compliance: contract.CompliancePortable}, true},
			{&contract.Manifest{Compliance: contract.ComplianceC89LP64}, false},
			{&contract.Manifest{Compliance: contract.ComplianceGNU99Linux}, false},
			{&contract.Manifest{Compliance: contract.ComplianceC23Strict}, false},
			{&contract.Manifest{Compliance: contract.ComplianceCxx17Strict}, false},
			{&contract.Manifest{Mode: contract.ModeAdopted}, false},
		} {
			if got := isTier0Manifest(c.m); got != c.want {
				t.Errorf("isTier0Manifest(%+v) = %v, want %v", c.m, got, c.want)
			}
		}
	})

	t.Run("classify_gotocc_frontend_skip", func(t *testing.T) {
		out := "/slice/formal.cpp:14:5: error: unsupported C++20 concept\n"
		reason, ok := detectCBMCFrontendSkip(out, "/slice", "--cpp11")
		if !ok || !strings.Contains(reason, "formal.cpp:14") || !strings.Contains(reason, "raw:") {
			t.Fatalf("got (%q, %v), want skip with formal.cpp:14", reason, ok)
		}
	})

	// When cbmc is available locally (e.g. inside the container), also run the live fixtures.
	if _, err := exec.LookPath("cbmc"); err == nil {
		t.Run("live_fixtures", func(t *testing.T) {
			root, err := filepath.Abs("../..")
			if err != nil {
				t.Fatal(err)
			}
			v := &CBMCVerifier{}

			okDir := filepath.Join(root, "testdata", "cbmc_cxx_ok")
			okM, err := contract.LoadManifest(okDir)
			if err != nil {
				t.Fatalf("load cbmc_cxx_ok: %v", err)
			}
			okOut := v.Verify(context.Background(), okDir, okM)
			if okOut.Gate.Status != diag.StatusPass || !strings.Contains(okOut.Gate.Summary, "--cpp11") {
				t.Fatalf("cbmc_cxx_ok: got (%s, %q), want pass with --cpp11", okOut.Gate.Status, okOut.Gate.Summary)
			}

			failDir := filepath.Join(root, "testdata", "negative", "53_cbmc_cxx_assert_fail")
			failM, err := contract.LoadManifest(failDir)
			if err != nil {
				t.Fatalf("load 53_cbmc_cxx_assert_fail: %v", err)
			}
			failOut := v.Verify(context.Background(), failDir, failM)
			if failOut.Gate.Status != diag.StatusFail {
				t.Fatalf("53_cbmc_cxx_assert_fail: got %s, want fail", failOut.Gate.Status)
			}
			if len(failOut.Diags) == 0 || failOut.Diags[0].File != "formal_cbmc_cxx.cpp" || failOut.Diags[0].Line != 9 {
				t.Fatalf("53_cbmc_cxx_assert_fail: expected formal_cbmc_cxx.cpp:9 diagnostic, got %+v", failOut.Diags)
			}
		})
	}
}

// TestL5FrontendFailureByTier runs verifyProgram and runCBMCWithAsm against
// fake cbmc and goto-cc binaries that print a front-end parse error (CP
// 8.11d): a Tier 0 slice fails with T-L5-CBMC-FRONTEND, a C23 slice keeps the
// honest skip.
func TestL5FrontendFailureByTier(t *testing.T) {
	bin := t.TempDir()
	fake := "#!/bin/sh\necho \"file /workspace/src/t_x.c line 6 function f: syntax error before 'x'\"\necho 'PARSING ERROR'\nexit 6\n"
	for _, name := range []string{"cbmc", "goto-cc"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	slice, work := t.TempDir(), t.TempDir()
	v := &CBMCVerifier{}
	for _, c := range []struct {
		name       string
		m          *contract.Manifest
		wantStatus string
		wantRule   string
	}{
		{"tier0", &contract.Manifest{Name: "t_x", AssertSites: &sites.Table{}}, diag.StatusFail, "T-L5-CBMC-FRONTEND"},
		{"c23", &contract.Manifest{Name: "t_x", Compliance: contract.ComplianceC23Strict, AssertSites: &sites.Table{}}, diag.StatusSkipped, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := v.verifyProgram(context.Background(), slice, work, "--c89", []string{"--c89", "t_x.c"}, c.m)
			if out.Gate.Status != c.wantStatus {
				t.Fatalf("verifyProgram status = %s (%q), want %s", out.Gate.Status, out.Gate.Summary, c.wantStatus)
			}
			if c.wantRule != "" && (len(out.Diags) != 1 || out.Diags[0].RuleID != c.wantRule) {
				t.Fatalf("verifyProgram diags = %+v, want one %s", out.Diags, c.wantRule)
			}
			// The goto-cc step inside verifyProgram: a slice with assembly.
			asmSlice := t.TempDir()
			if err := os.WriteFile(filepath.Join(asmSlice, "t_x_add.x86_64.S"), []byte("\t.globl t_x_add\nt_x_add:\n\tret\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			am := *c.m
			am.Sources = []string{"t_x_add.x86_64.S"}
			if syms := asmSymbols(asmSlice, &am); len(syms) != 1 {
				t.Fatalf("asmSymbols = %v, want [t_x_add]", syms)
			}
			out = v.verifyProgram(context.Background(), asmSlice, t.TempDir(), "--c89", []string{"--c89", "t_x.c"}, &am)
			if out.Gate.Status != c.wantStatus {
				t.Fatalf("verifyProgram (assembly) status = %s (%q), want %s", out.Gate.Status, out.Gate.Summary, c.wantStatus)
			}
			if c.wantRule != "" && (len(out.Diags) != 1 || out.Diags[0].RuleID != c.wantRule) {
				t.Fatalf("verifyProgram (assembly) diags = %+v, want one %s", out.Diags, c.wantRule)
			}
			_, fail := runCBMCWithAsm(context.Background(), "L5-cbmc", slice, work, "--c89", []string{"--c89", "t_x.c"}, assembly{syms: []string{"t_x_asm"}}, isTier0Manifest(c.m))
			if fail == nil || fail.Gate.Status != c.wantStatus {
				t.Fatalf("runCBMCWithAsm = %+v, want status %s", fail, c.wantStatus)
			}
			if c.wantRule != "" && (len(fail.Diags) != 1 || fail.Diags[0].RuleID != c.wantRule) {
				t.Fatalf("runCBMCWithAsm diags = %+v, want one %s", fail.Diags, c.wantRule)
			}
		})
	}
}

// TestL5MergeKeepsFrontendFailure pins the multi-program fold (CP 8.11d): one
// program's Tier 0 front-end failure fails the gate whatever order a skipped
// program comes in, and its diagnostic survives.
func TestL5MergeKeepsFrontendFailure(t *testing.T) {
	_, fdiags := cbmcFrontendFailure("L5-cbmc", "skipped (--c89: syntax error before 'x' at t_x.c:6; raw: x)")
	fail := gateOutput{Gate: diag.GateResult{Name: "L5-cbmc", Status: diag.StatusFail}, Diags: fdiags}
	skip := gateOutput{Gate: diag.GateResult{Name: "L5-cbmc", Status: diag.StatusSkipped, Summary: "skipped (unreachable)"}}
	pass := gateOutput{Gate: diag.GateResult{Name: "L5-cbmc", Status: diag.StatusPass}}
	for _, outs := range [][]gateOutput{{skip, fail}, {fail, skip}, {pass, fail, skip}, {skip, pass, fail}} {
		got := mergeL5Programs("L5-cbmc", []string{"a", "b", "c"}[:len(outs)], outs)
		if got.Gate.Status != diag.StatusFail {
			t.Fatalf("merged status = %s, want fail", got.Gate.Status)
		}
		found := false
		for _, d := range got.Diags {
			found = found || d.RuleID == "T-L5-CBMC-FRONTEND"
		}
		if !found {
			t.Fatalf("merged diags %+v lack T-L5-CBMC-FRONTEND", got.Diags)
		}
	}
}

// TestLocateAssertFailures (CP 9.13c, for CP 4.6c): outside Tier 0 a failed
// t_assert is reported at its call, in C and in C++, and never in a temporary
// copy of the runtime. Until then every such finding named
// /tmp/.../tartarus_runtime_verify.c:16.
func TestLocateAssertFailures(t *testing.T) {
	bin, work, slice := t.TempDir(), t.TempDir(), t.TempDir()
	trace := func(file, fn string) string {
		return "[t_assert_fail.assertion.1] line 16 t_assert_fail reached: FAILURE\n\nTrace for t_assert_fail.assertion.1:\n\n" +
			"State 5 file " + file + " function " + fn + " line 6 thread 0\n----\n  ok=1\n\n" +
			"State 9 file " + file + " function " + fn + " line 9 thread 0\n----\n  ok=0\n\n" +
			"State 10 file " + file + " function other line 3 thread 1\n----\n  x=0\n\n" +
			"State 11 file " + work + "/cbmc-runtime/tartarus_runtime.c function t_assert line 15 thread 0\n----\n  site=0u\n\n" +
			"Violated property:\n  file " + work + "/cbmc-runtime/tartarus_runtime_verify.c function t_assert_fail line 16 thread 0\n"
	}
	prog := work // the program's own directory
	run := func(t *testing.T, out string) []diag.Diagnostic {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "out"), []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		fake := "#!/bin/sh\necho \"$*\" >" + bin + "/args\ncat " + bin + "/out\nexit 10\n"
		if err := os.WriteFile(filepath.Join(bin, "cbmc"), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		diags := []diag.Diagnostic{
			{File: work + "/cbmc-runtime/tartarus_runtime_verify.c", Line: 16, Message: "Property t_assert_fail.assertion.1 failed at line 16: t_assert_fail reached"},
			{File: "x.c", Line: 3, Message: "Property f.overflow.1 failed at line 3: arithmetic overflow"},
		}
		locateAssertFailures(context.Background(), slice, prog, []string{"--cpp11", "x.cpp"}, diags)
		if diags[1].File != "x.c" || diags[1].Line != 3 {
			t.Errorf("another property moved: %+v", diags[1])
		}
		return diags
	}
	// Alone, and as one of several programs of a stage (runProgramAt).
	if err := os.Mkdir(filepath.Join(work, "prog-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, prog = range []string{work, filepath.Join(work, "prog-1")} {
		for file, fn := range map[string]string{"formal.cpp": "main()", "formal.c": "main", "box.cpp": "ns::Box::add(this,unsigned_int)"} {
			d := run(t, trace(filepath.Join(slice, file), fn))[0]
			if d.File != file || d.Line != 9 || !strings.Contains(d.Message, "t_assert") {
				t.Errorf("%s in %s: %+v, want %s:9", fn, prog, d, file)
			}
		}
	}
	args, err := os.ReadFile(filepath.Join(bin, "args"))
	if err != nil || strings.TrimSpace(string(args)) != "--cpp11 x.cpp --trace --property t_assert_fail.assertion.1" {
		t.Errorf("cbmc ran with %q (%v)", args, err)
	}
	// CP 9.13d: a program with assembly was checked as an instrumented goto
	// program; the counterexample comes from that one, with the same checks.
	if got, want := strings.Join(asmCheckArgs(work, []string{"--c99", "--unwind", "4", "-I/x", "--signed-overflow-check", "a.c", "b.c"}), " "),
		"--unwind 4 --signed-overflow-check "+work+"/slice-asm.gb"; got != want {
		t.Errorf("asmCheckArgs = %q, want %q", got, want)
	}
	// No trace, or one cut off before its end: the finding stays as it was.
	whole := trace(filepath.Join(slice, "formal.c"), "main")
	for _, out := range []string{"VERIFICATION FAILED\n", whole[:strings.Index(whole, "Violated")]} {
		if d := run(t, out)[0]; d.File != work+"/cbmc-runtime/tartarus_runtime_verify.c" || d.Line != 16 || !strings.HasPrefix(d.Message, "Property t_assert_fail") {
			t.Errorf("a missing trace changed the finding: %+v", d)
		}
	}
}
