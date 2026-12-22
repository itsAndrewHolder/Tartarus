package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// secureZeroU32Body returns the text of t_secure_zero_u32, from its definition
// line to the closing brace, as it appears in src (CP 6.9).
func secureZeroU32Body(t *testing.T, src, where string) string {
	t.Helper()
	start := strings.Index(src, "void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)\n{")
	if start < 0 {
		t.Fatalf("%s: no t_secure_zero_u32 definition", where)
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		t.Fatalf("%s: t_secure_zero_u32 has no closing brace", where)
	}
	return src[start : start+end+3]
}

// objdumpFunc returns the disassembly lines of fn from an objdump -dr listing.
func objdumpFunc(listing, fn string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(listing, "\n") {
		if strings.HasSuffix(line, "<"+fn+">:") {
			in = true
			continue
		}
		if in && strings.TrimSpace(line) == "" {
			break
		}
		if in {
			out = append(out, line)
		}
	}
	return out
}

var (
	// A 32-bit zero store to memory (the wipe store, not a spill).
	asmStoreRe = regexp.MustCompile(`\tmovl\s+\$0x0,-?(0x[0-9a-f]+)?\(%`)
	// A conditional jump (a loop edge when it goes backwards; jmp excluded).
	asmJumpRe = regexp.MustCompile(`^\s*([0-9a-f]+):\s+j(?:[a-ln-z]|m[a-oq-z])[a-z]*\s+([0-9a-f]+) <`)
)

// asmFuncShape reports whether the function body holds a store inside a
// backward-jump loop, and whether it calls or tail-jumps to memset.
func asmFuncShape(lines []string) (storeInLoop, memset bool) {
	type insn struct {
		addr  uint64
		store bool
	}
	var insns []insn
	var loops [][2]uint64
	for _, l := range lines {
		if strings.Contains(l, "memset") {
			memset = true
		}
		f := strings.SplitN(strings.TrimSpace(l), ":", 2)
		if len(f) != 2 {
			continue
		}
		addr, err := strconv.ParseUint(f[0], 16, 64)
		if err != nil {
			continue
		}
		insns = append(insns, insn{addr: addr, store: asmStoreRe.MatchString(l)})
		if m := asmJumpRe.FindStringSubmatch(l); m != nil {
			from, err1 := strconv.ParseUint(m[1], 16, 64)
			to, err2 := strconv.ParseUint(m[2], 16, 64)
			if err1 == nil && err2 == nil && to < from {
				loops = append(loops, [2]uint64{to, from})
			}
		}
	}
	for _, lp := range loops {
		for _, in := range insns {
			if in.store && in.addr >= lp[0] && in.addr <= lp[1] {
				storeInLoop = true
			}
		}
	}
	return storeInLoop, memset
}

// TestSecureZeroStoresKept (CP 6.9): an optimizing host build of the runtime
// keeps the word stores of t_secure_zero_u32 in a loop and never calls
// memset; the control (the same loop without volatile) shows the detector
// sees the memset the optimizer substitutes for an ordinary zeroing loop.
func TestSecureZeroStoresKept(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	objdump, err := exec.LookPath("objdump")
	if err != nil {
		t.Skip("objdump not on PATH")
	}
	disasm := func(t *testing.T, src, opt string) string {
		t.Helper()
		obj := filepath.Join(t.TempDir(), "o.o")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		args := []string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", opt, "-fno-lto",
			"-I" + filepath.Join(root, "include", "lanes", "x86_64-gcc"),
			"-I" + filepath.Join(root, "include"), "-c", src, "-o", obj}
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile %s %s: %v\n%s", src, opt, err, out)
		}
		out, err := exec.CommandContext(ctx, objdump, "-dr", "--no-show-raw-insn", obj).CombinedOutput()
		if err != nil {
			t.Fatalf("objdump: %v\n%s", err, out)
		}
		return string(out)
	}

	t.Run("no_memset_call", func(t *testing.T) {
		for _, opt := range []string{"-O2", "-O3"} {
			listing := disasm(t, filepath.Join(root, "include", "tartarus_runtime.c"), opt)
			lines := objdumpFunc(listing, "t_secure_zero_u32")
			if len(lines) == 0 {
				t.Fatalf("%s: t_secure_zero_u32 not in the disassembly", opt)
			}
			loop, memset := asmFuncShape(lines)
			if memset {
				t.Fatalf("%s: t_secure_zero_u32 calls memset:\n%s", opt, strings.Join(lines, "\n"))
			}
			if !loop {
				t.Fatalf("%s: no store inside a loop in t_secure_zero_u32:\n%s", opt, strings.Join(lines, "\n"))
			}
		}
	})

	t.Run("control_plain_loop_becomes_memset", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "plain.c")
		writeFixtureFile(t, src, "#include \"tartarus.h\"\n\n"+
			"void plain_zero_u32(t_u32 *p, t_u32 n_words);\n\n"+
			"void plain_zero_u32(t_u32 *p, t_u32 n_words)\n{\n    t_u32 i;\n\n"+
			"    for (i = 0U; i < n_words; ++i) {\n        p[i] = 0U;\n    }\n}\n")
		lines := objdumpFunc(disasm(t, src, "-O2"), "plain_zero_u32")
		if _, memset := asmFuncShape(lines); !memset {
			t.Fatalf("control: the non-volatile loop was not turned into memset, so the check above proves nothing:\n%s",
				strings.Join(lines, "\n"))
		}
	})
}

// TestSecureZeroRuns (CP 6.9): the runtime body clears a window and nothing
// beside it on x86_64 and i386; the DOS and LEON3 lanes run it through the
// tests of t_sha256.
func TestSecureZeroRuns(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus_runtime.c"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "run.c")
	writeFixtureFile(t, file, "#include \"tartarus.h\"\n\n"+secureZeroU32Body(t, string(src), "tartarus_runtime.c")+`
void t_assert(t_bool ok)
{
    if (!ok) {
        __builtin_trap();
    }
}

int main(void)
{
    t_u32 b[8];
    t_u32 off;
    t_u32 n;
    t_u32 i;

    for (off = 0U; off <= 8U; ++off) {
        for (n = 0U; n <= (8U - off); ++n) {
            for (i = 0U; i < 8U; ++i) {
                b[i] = 0xA5A5A5A5U + i;
            }
            t_secure_zero_u32(&b[off], n);
            for (i = 0U; i < 8U; ++i) {
                if (b[i] != (((i >= off) && (i < (off + n))) ? 0U : (0xA5A5A5A5U + i))) {
                    return 1;
                }
            }
        }
    }
    return 0;
}
`)
	for _, ln := range []struct{ name, flag, types string }{{"x86_64", "-m64", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}} {
		t.Run(ln.name, func(t *testing.T) {
			if ln.name == "i386" && !hostLinksM32(t, gcc) {
				t.Skip("host cannot build for i386")
			}
			bin := filepath.Join(dir, ln.name)
			if out, err := exec.Command(gcc, "-std=c89", ln.flag, "-O2", "-Wall", "-Wextra", "-Werror",
				"-I../../include/lanes/"+ln.types, "-I../../include", file, "-o", bin).CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			if out, err := exec.Command(bin).CombinedOutput(); err != nil {
				t.Fatalf("a window was not cleared, or a neighbour was: %v\n%s", err, out)
			}
		})
	}
}

// secureZeroHarness proves t_secure_zero_u32 on a symbolic window of a
// symbolic 8-word buffer: every word in [off, off+n) is zero afterwards and
// every other word keeps its value. n = 0 with a NULL pointer is also legal.
const secureZeroHarness = `#include "tartarus.h"

int main(void)
{
    t_u32 buf[8];
    t_u32 old[8];
    t_u32 off = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_u32 i;

    t_assume(off <= 8U);
    t_assume(n <= (8U - off));
    for (i = 0U; i < 8U; ++i) {
        buf[i] = t_nondet_u32();
        old[i] = buf[i];
    }
    t_secure_zero_u32(&buf[off], n);
    for (i = 0U; i < 8U; ++i) {
        if ((i >= off) && (i < (off + n))) {
            __CPROVER_assert(buf[i] == 0U, "window word zeroed");
        } else {
            __CPROVER_assert(buf[i] == old[i], "neighbour word unchanged");
        }
    }
    t_secure_zero_u32(NULL, 0U);
    return 0;
}
`

// TestSecureZeroU32Proof (CP 6.9): CBMC proves the zero and neighbour
// properties of the runtime body, a mutant that skips the last word fails,
// and every shipped copy (DOS, LEON3, export assets) is the same body.
func TestSecureZeroU32Proof(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	body := secureZeroU32Body(t, read("include/tartarus_runtime.c"), "include/tartarus_runtime.c")

	t.Run("copies_identical", func(t *testing.T) {
		for _, rel := range []string{"arch/dos/tartarus_dos_runtime.c", "arch/leon3/leon3_runtime.c", "internal/export/runtime_assets.go"} {
			if got := secureZeroU32Body(t, read(rel), rel); got != body {
				t.Errorf("%s: t_secure_zero_u32 differs from include/tartarus_runtime.c:\n%s", rel, got)
			}
		}
		exp := read("internal/export/export.go")
		if !strings.Contains(exp, "static "+body) {
			t.Errorf("internal/export/export.go: the static t_secure_zero_u32 copy differs from include/tartarus_runtime.c")
		}
	})

	t.Run("cbmc_zero_and_neighbours", func(t *testing.T) {
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			image = "tartarus:dev"
		}
		if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
			t.Skipf("image %s not present: %v", image, err)
		}
		work := t.TempDir()
		copyDirForMigrateTest(t, filepath.Join(root, "include"), filepath.Join(work, "include"))
		inject := "#include \"tartarus_cprover.h\"\n"
		writeFixtureFile(t, filepath.Join(work, "verify.c"), inject+read("include/tartarus_runtime_verify.c"))
		writeFixtureFile(t, filepath.Join(work, "shim.c"), overlapAssertShim)
		writeFixtureFile(t, filepath.Join(work, "sz.c"), "#include \"tartarus.h\"\n\n"+body)
		mutant := strings.Replace(body, "i < n_words", "(i + 1U) < n_words", 1)
		if mutant == body {
			t.Fatal("mutant: loop bound not found in the body")
		}
		writeFixtureFile(t, filepath.Join(work, "mut.c"), "#include \"tartarus.h\"\n\n"+mutant)
		writeFixtureFile(t, filepath.Join(work, "h.c"), inject+secureZeroHarness)
		cbmc := "cbmc -I include/lanes/analysis -I include --object-bits 12 " +
			"--bounds-check --pointer-check --unsigned-overflow-check --unwind 10 --unwinding-assertions"
		script := "set -u\n" +
			cbmc + " h.c sz.c verify.c shim.c > /tmp/ok.log 2>&1; echo \"ok_exit=$?\"\n" +
			"grep -E 'VERIFICATION (SUCCESSFUL|FAILED)' /tmp/ok.log\n" +
			cbmc + " h.c mut.c verify.c shim.c > /tmp/mut.log 2>&1; echo \"mut_exit=$?\"\n" +
			"grep -E 'window word zeroed.*FAILURE' /tmp/mut.log\n" +
			"tail -n 30 /tmp/ok.log /tmp/mut.log >&2\n"
		writeFixtureFile(t, filepath.Join(work, "run.sh"), script)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		stdout, stderr, err := docker.RunToolInSandbox(ctx, image, work, "sh", "run.sh")
		if err != nil {
			t.Fatalf("cbmc run: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		t.Logf("CBMC:\n%s", stdout)
		for _, want := range []string{"ok_exit=0", "VERIFICATION SUCCESSFUL", "mut_exit=10", "window word zeroed"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("CBMC: missing %q\nstdout:\n%s\nstderr:\n%s", want, stdout, stderr)
			}
		}
	})
}
