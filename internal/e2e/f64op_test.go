package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// f64OpProbe is a slice source with one double multiply or divide per marked
// line (bare, compound, mixed int*double) and the forms the rule allows.
const f64OpProbe = `#include "tartarus.h"
double probe_ops(double a, double b, int n, float f, float g)
{
    double x = a * b;                 /* line 4: refused */
    double y = a / b;                 /* line 5: refused */
    double z = (double)n * a;         /* line 6: refused */
    float h = f * g;                  /* float: allowed */
    double s = a + b - x;             /* add and sub: allowed */
    int k = n * 3;                    /* integer: allowed */
    (void)k;
    (void)h;
    x *= y;                           /* line 12: refused */
    z /= s;                           /* line 13: refused */
    return x + z;
}
`

// runF64OpLint lints the probe as one slice with the given name and
// compliance inside the image and returns the T-L1-F64-OP lines.
func runF64OpLint(t *testing.T, image, sliceName, compliance string) []int {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(f64OpProbe), 0o666); err != nil {
		t.Fatal(err)
	}
	args := []string{"tartarus-lint", "--mode=pure", "--env=freestanding", "--memory=no_alloc",
		"--slice-dir=/w", "--slice-name=" + sliceName, "--slice-mode=greenfield", "--triage=tartarus_core",
		"--compliance=" + compliance, "/w/probe.c", "--", "-std=c89",
		"-I/opt/tartarus/include/lanes/x86_64-gcc", "-I/opt/tartarus/include"}
	// tartarus-lint exits nonzero on findings; the JSON is what matters.
	out := objConstDocker(t, image, dir, strings.Join(args, " ")+"; true")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil {
		t.Fatalf("lint output: %v\n%s", err, out)
	}
	var lines []int
	for _, d := range ds {
		if d.RuleID == "T-L1-F64-OP" {
			lines = append(lines, d.Line)
		}
	}
	slices.Sort(lines)
	return lines
}

// TestF64OpRule (CP 6.10b): T-L1-F64-OP refuses every *, /, *= and /= with
// a double operand in a Tier 0 slice and nothing else; core/t_f64 (the slice
// named t_f64) and non-portable tiers are exempt.
func TestF64OpRule(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	_, image, _ := requireE2E(t)
	t.Run("bare_double_mul_refused", func(t *testing.T) {
		got := runF64OpLint(t, image, "probe", "portable")
		if want := []int{4, 5, 6, 12, 13}; fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("T-L1-F64-OP lines %v; want %v", got, want)
		}
	})
	t.Run("t_f64_and_other_tiers_exempt", func(t *testing.T) {
		for _, c := range []struct{ name, compliance string }{{"t_f64", "portable"}, {"probe", "c99_strict"}} {
			if got := runF64OpLint(t, image, c.name, c.compliance); len(got) != 0 {
				t.Errorf("slice %s (%s): T-L1-F64-OP at lines %v; want none", c.name, c.compliance, got)
			}
		}
	})
}
