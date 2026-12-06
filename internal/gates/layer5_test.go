package gates

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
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
		out := "CBMC version 6.6.0\nVERIFICATION SUCCESSFUL\n"
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 0, out, "/slice", "--cpp11", 4)
		if st != diag.StatusPass || !strings.Contains(sum, "--cpp11") || len(diags) != 0 {
			t.Fatalf("got (%s, %q, %d diags), want pass with --cpp11", st, sum, len(diags))
		}
		stG, sumG, diagsG := classifyCBMCOutput("L5-cbmc", 0, out, "/slice", "--gcc --c11", 4)
		if stG != diag.StatusPass || !strings.Contains(sumG, "--gcc") || len(diagsG) != 0 {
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
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 10, out, "/slice", "--cpp11", 4)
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

	t.Run("classify_parse_error_honest_skip", func(t *testing.T) {
		out := strings.Join([]string{
			"CBMC version 6.6.0 (cbmc-6.6.0) 64-bit x86_64 linux",
			"file /usr/include/c++/14/type_traits line 92: parse error before 'constexpr operator value_type ('",
			"PARSING ERROR",
		}, "\n")
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 6, out, "/slice", "--cpp11", 4)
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
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 6, out, "/slice", "--cpp11", 4)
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
		st, sum, diags := classifyCBMCOutput("L5-cbmc", 0, "CBMC version 6.6.0\n", "/slice", "--cpp11", 4)
		if st != diag.StatusFail || !strings.Contains(sum, "no verdict") || len(diags) != 1 {
			t.Fatalf("got (%s, %q, %d diags), want fail with no verdict", st, sum, len(diags))
		}
	})

	t.Run("classify_cli_unsupported_option_not_skip", func(t *testing.T) {
		st, _, diags := classifyCBMCOutput("L5-cbmc", 1, "cbmc: unsupported option --bogus\n", "/slice", "--cpp11", 4)
		if st != diag.StatusFail || len(diags) != 1 {
			t.Fatalf("got (%s, %d diags), want fail for CLI option error", st, len(diags))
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
