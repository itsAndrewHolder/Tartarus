package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// f64Repo is the repository root seen from this package's tests.
var f64Repo = filepath.Join("..", "..")

// skipIfHostLacksM32 skips the test when a failed host `gcc -m32` build
// failed only because the 32-bit multilib is not installed: the linker cannot
// find the 32-bit libraries, or the preprocessor cannot find the 32-bit libc
// headers. Under CI (CI=true, as GitHub Actions sets) it fails instead: ci.yml installs gcc-multilib,
// so the runner must prove these claims, not skip them. Any other build
// error stays a failure for the caller.
func skipIfHostLacksM32(t *testing.T, out []byte) {
	t.Helper()
	s := string(out)
	if !strings.Contains(s, "cannot find") &&
		!strings.Contains(s, "fatal error: bits/libc-header-start.h: No such file or directory") &&
		!strings.Contains(s, "fatal error: gnu/stubs-32.h: No such file or directory") {
		return
	}
	if os.Getenv("CI") == "true" {
		t.Fatalf("CI host gcc cannot build -m32 (is gcc-multilib installed?): %s", out)
	}
	t.Skipf("host gcc cannot build -m32: %s", out)
}

// runF64Harness builds testdata/f64mul_harness.c with the core/t_f64
// reference, one target and the pair t_u64 backend, runs it, and returns its
// vectors/differences/raw_differences counts.
func runF64Harness(t *testing.T, target string, laneInc string, flags ...string) (vectors, diffs, raw int) {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "f64mul")
	inc := []string{"-I" + filepath.Join(f64Repo, "core", "t_f64"), "-I" + filepath.Join(f64Repo, "core", "t_u64"),
		"-I" + filepath.Join(f64Repo, "include"), "-I" + filepath.Join(f64Repo, "include", "lanes", laneInc)}
	args := append(append(append([]string{}, flags...), "-O2", fpContractOff), inc...)
	args = append(args, filepath.Join("testdata", "f64mul_harness.c"),
		filepath.Join(f64Repo, "core", "t_f64", "t_f64_ref.c"),
		filepath.Join(f64Repo, "core", "t_f64", target),
		filepath.Join(f64Repo, "core", "t_u64", "t_u64_pair.c"), "-o", bin)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
		if strings.Contains(strings.Join(flags, " "), "-m32") {
			skipIfHostLacksM32(t, out)
		}
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	m := regexp.MustCompile(`vectors=(\d+) differences=(\d+) raw_differences=(\d+)`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("harness output: %s", out)
	}
	atoi := func(s string) int {
		n := 0
		for _, c := range s {
			n = n*10 + int(c-'0')
		}
		return n
	}
	t.Logf("%s", strings.TrimSpace(string(out)))
	return atoi(m[1]), atoi(m[2]), atoi(m[3])
}

// f64Insns returns one function's instructions from an object file, without
// raw bytes or addresses (objdump -d), via the CP 6.9 objdumpFunc helper.
func f64Insns(t *testing.T, obj, name string) []string {
	t.Helper()
	out, err := exec.Command("objdump", "-d", "--no-show-raw-insn", obj).Output()
	if err != nil {
		t.Skipf("objdump: %v", err)
	}
	var insns []string
	for _, line := range objdumpFunc(string(out), name) {
		if i := strings.Index(line, ":"); i >= 0 {
			insns = append(insns, strings.Join(strings.Fields(line[i+1:]), " "))
			// Stop at the return: what follows is alignment padding
			// before the next function.
			if strings.HasPrefix(insns[len(insns)-1], "ret") {
				break
			}
		}
	}
	return insns
}

// TestF64Mul (CP 6.10a): the t_f64 reference equals binary64 hardware on
// 8,000,000 vectors; the x87 target equals the reference at Open Watcom's
// 53-bit precision while the raw x87 operator does not (control); and the
// binary64 target compiles to exactly the bare operator.
func TestF64Mul(t *testing.T) {
	testF64Op(t, "", 8000000)
	t.Run("binary64_target_bare_operator", func(t *testing.T) { f64BareOperator(t, "t_f64_mul") })
}

// TestF64Div (CP 6.10b): the same three claims for t_f64_div, with the
// harness built for division (-DOP_DIV): 13,000,000 vectors, 5,000,000 of
// them quotients near DBL_MIN, near overflow and exact subnormal ties. Since
// CP 8.11b the pairs outside t_f64_div's precondition go through
// t_f64_div_checked, and the binary64 target is its precondition check plus
// the bare operator.
func TestF64Div(t *testing.T) {
	testF64Op(t, "-DOP_DIV", 13000000)
	t.Run("binary64_target_bare_operator", func(t *testing.T) { f64BareOperator(t, "t_f64_div") })
}

// testF64Op runs the reference and x87 subtests for one operation; op is ""
// (multiply) or "-DOP_DIV".
func testF64Op(t *testing.T, op string, want int) {
	var opFlags []string
	if op != "" {
		opFlags = []string{op}
	}
	t.Run("reference_matches_binary64", func(t *testing.T) {
		n, diffs, _ := runF64Harness(t, "t_f64_binary64.c", "x86_64-gcc", opFlags...)
		if n < want || diffs != 0 {
			t.Fatalf("vectors=%d differences=%d; want >= %d and 0", n, diffs, want)
		}
	})
	t.Run("x87_target_matches_reference", func(t *testing.T) {
		n, diffs, raw := runF64Harness(t, "t_f64_x87.c", "i386-gcc", append([]string{"-m32", "-mfpmath=387", "-DX87"}, opFlags...)...)
		if n < want || diffs != 0 {
			t.Fatalf("vectors=%d differences=%d; want >= %d and 0", n, diffs, want)
		}
		if raw == 0 {
			t.Fatal("the raw x87 operator matched the reference everywhere: the control vectors no longer reach the hazard")
		}
	})
}

// f64AbsTarget matches objdump's absolute address before a symbol-relative
// annotation ("jb 30 <t_f64_div+0x20>", "# 1c <t_f64_div+0xc>").
var f64AbsTarget = regexp.MustCompile(`[0-9a-f]+ <[A-Za-z_][A-Za-z0-9_.]*(\+0x[0-9a-f]+)?>`)

// f64RelInsns keeps only the function-relative part of each branch target
// and RIP annotation, so two functions at different offsets compare equal
// when their code is the same.
func f64RelInsns(insns []string) []string {
	out := make([]string, len(insns))
	for i, in := range insns {
		out[i] = f64AbsTarget.ReplaceAllString(in, "<fn$1>")
	}
	return out
}

// f64DivBody is t_f64_div's body in core/t_f64/t_f64_binary64.c (CP 8.11b),
// whitespace-normalised and without comments: its precondition check (one
// relational test per assertion, and a sign test for the nonzero divisor)
// and the bare operator, nothing more.
const f64DivBody = "double q = 0.0; " +
	"t_assert(a <= 1.7976931348623157e308); t_assert(a >= -1.7976931348623157e308); " +
	"t_assert(b <= 1.7976931348623157e308); t_assert(b >= -1.7976931348623157e308); " +
	"t_assert((b > 0.0) || (b < 0.0)); if (b > 0.0) { q = a / b; } else { t_assert(b < 0.0); q = a / b; } return q;"

// f64CComment matches a C block comment.
var f64CComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// f64BareOperator checks that the binary64 target fn compiles to exactly the
// bare operator on x86_64 and on i386 with SSE2 (for t_f64_div, after its
// precondition check, CP 8.11b).
func f64BareOperator(t *testing.T, fn string) {
	body := "return a * b;"
	if fn == "t_f64_div" {
		body = f64DivBody
		src, err := os.ReadFile(filepath.Join(f64Repo, "core", "t_f64", "t_f64_binary64.c"))
		if err != nil {
			t.Fatal(err)
		}
		flat := strings.Join(strings.Fields(f64CComment.ReplaceAllString(string(src), " ")), " ")
		if !strings.Contains(flat, "double t_f64_div(double a, double b) { "+f64DivBody+" }") {
			t.Fatalf("t_f64_binary64.c t_f64_div body is no longer %q", f64DivBody)
		}
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	bare := filepath.Join(dir, "bare.c")
	bareSrc := "typedef int t_bool; void t_assert(t_bool ok);\ndouble bare_op(double a, double b) { " + body + " }\n"
	if err := os.WriteFile(bare, []byte(bareSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, lane := range []struct {
		inc   string
		flags []string
	}{
		{"x86_64-gcc", nil},
		{"i386-gcc", append([]string{"-m32"}, i386FloatArgs...)},
	} {
		base := append(append([]string{}, lane.flags...), cStdArgs(nil)[0], "-O2", fpContractOff, "-c")
		tobj := filepath.Join(dir, lane.inc+"-t.o")
		bobj := filepath.Join(dir, lane.inc+"-b.o")
		targs := append(append([]string{}, base...), "-I"+filepath.Join(f64Repo, "core", "t_f64"),
			"-I"+filepath.Join(f64Repo, "include"), "-I"+filepath.Join(f64Repo, "include", "lanes", lane.inc),
			filepath.Join(f64Repo, "core", "t_f64", "t_f64_binary64.c"), "-o", tobj)
		if out, err := exec.Command(gcc, targs...).CombinedOutput(); err != nil {
			if lane.flags != nil {
				skipIfHostLacksM32(t, out)
			}
			t.Fatalf("%s target: %v\n%s", lane.inc, err, out)
		}
		if out, err := exec.Command(gcc, append(append([]string{}, base...), bare, "-o", bobj)...).CombinedOutput(); err != nil {
			t.Fatalf("%s bare: %v\n%s", lane.inc, err, out)
		}
		got, want := f64RelInsns(f64Insns(t, tobj, fn)), f64RelInsns(f64Insns(t, bobj, "bare_op"))
		if len(want) == 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: %s is not the bare operator:\n%s\nwant:\n%s", lane.inc, fn, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
