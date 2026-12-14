package gates

import (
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

func TestExtractUncoveredFunctions(t *testing.T) {
	fullJSON := `{
  "data": [{
    "functions": [
      {"name": "fn_covered", "count": 4},
      {"name": "fn_dead", "count": 0},
      {"name": "fn_also_dead", "count": 0}
    ]
  }]
}`
	got := extractUncoveredFunctions([]byte(fullJSON))
	if len(got) != 2 || got[0] != "fn_dead" || got[1] != "fn_also_dead" {
		t.Fatalf("unexpected uncovered functions: %v", got)
	}
}

// TestL4AsanUBSanFloatFlags (CP 8.10, Dir 4.15) pins that L4-asan-ubsan
// enables float-divide-by-zero explicitly (alongside float-cast-overflow from
// -fsanitize=undefined) for normal slices and omits float-divide-by-zero only
// for core/t_f64, whose locked vectors verify IEEE 754 division by zero.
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
	const base = "-fsanitize=address,undefined,unsigned-integer-overflow"
	const normal = base + ",float-divide-by-zero"
	for _, tc := range []struct {
		m    *contract.Manifest
		want string
	}{
		{nil, normal},
		{&contract.Manifest{Name: "t_rtmath"}, normal},
		{&contract.Manifest{Name: "t_f64"}, base},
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
