package gates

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
// them quotients near DBL_MIN, near overflow and exact subnormal ties.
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

// f64BareOperator checks that the binary64 target fn compiles to exactly the
// bare operator on x86_64 and on i386 with SSE2.
func f64BareOperator(t *testing.T, fn string) {
	sym := "*"
	if fn == "t_f64_div" {
		sym = "/"
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	bare := filepath.Join(dir, "bare.c")
	if err := os.WriteFile(bare, []byte("double bare_op(double a, double b) { return a "+sym+" b; }\n"), 0o644); err != nil {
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
		got, want := f64Insns(t, tobj, fn), f64Insns(t, bobj, "bare_op")
		if len(want) == 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: %s is not the bare operator:\n%s\nwant:\n%s", lane.inc, fn, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
