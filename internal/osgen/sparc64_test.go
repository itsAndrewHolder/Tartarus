package osgen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSparc64Lane (CP 7.13e): the 64-bit SPARC rows of the table. Every seam
// function has a linux x sparc64 syscall row with a hook and a derived
// number, and its generated thunk has the one shape the 64-bit ABI allows:
// a wide 32-bit argument extended in place, the number in %g1, the 64-bit
// trap ta 0x6d (never the 32-bit ta 0x10), the carry of %xcc turned into
// -errno, every branch and return followed by its delay slot, and a call
// that cannot return ending in illtrap. A host cannot run SPARC code; the
// thunks run in the image on qemu-sparc64 and on the sun4u kernel
// (TestOsThunksSparcE2E, TestKernelLanesE2E).
func TestSparc64Lane(t *testing.T) {
	if !slices.Contains(CPUs, "sparc64") || UAPIHeaders["sparc64"] == "" {
		t.Fatal("sparc64 is not a CPU of the table with a UAPI header")
	}
	if slices.Contains(SanCPUs, "sparc64") {
		t.Fatal("the sanitizer hooks stay x86_64: no sanitizer runtime runs on the sparc64 lanes")
	}
	read := func(rel string) []byte {
		b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	rows, err := ParseTable(read(TablePath))
	if err != nil {
		t.Fatal(err)
	}
	nums, err := ParseNumbers(read(NumbersPath))
	if err != nil {
		t.Fatal(err)
	}
	nrs, err := numbersFor(rows, nums)
	if err != nil {
		t.Fatal(err)
	}
	byFunc := map[string]Row{}
	for _, r := range rows {
		if r.OS == "linux" && r.CPU == "sparc64" && r.Kind != KindHandler && r.Kind != KindRegop {
			if r.Kind != KindSyscall || r.Hook == "" {
				t.Errorf("row %s: kind %s, hook %q; want a syscall row with its hook", r.Func, r.Kind, r.Hook)
			}
			byFunc[r.Func] = r
		}
	}
	if len(byFunc) != len(Funcs) {
		t.Fatalf("%d linux sparc64 rows, want one per seam function (%d)", len(byFunc), len(Funcs))
	}
	seen := map[int]string{}
	for _, f := range Funcs {
		r, ok := byFunc[f.Decl]
		if !ok {
			t.Errorf("%s: no linux sparc64 row", f.Decl)
			continue
		}
		nr := nrs[[3]string{"linux", "sparc64", f.Decl}]
		if nr <= 0 {
			t.Errorf("%s: no derived number", f.Decl)
		}
		if other, dup := seen[nr]; dup {
			t.Errorf("%s and %s share number %d", f.Decl, other, nr)
		}
		seen[nr] = f.Decl
		path := r.ThunkPath()
		if want := "arch/linux/" + f.Symbol() + ".sparc64.S"; path != want {
			t.Errorf("%s: thunk path %s, want %s", f.Decl, path, want)
		}
		src := string(read(path))
		syms := f.Symbol()
		if f.Decl == SockOptDecl {
			syms += "," + SockOptSymbol // CP 7.17: the file also holds the socket option table
		}
		if !strings.HasPrefix(src, "/* @tartarus-asm arch=sparc64 ") || !strings.Contains(src, "symbols="+syms+" */") {
			t.Errorf("%s: stamp does not name arch sparc64 and %s", path, f.Symbol())
		}
		// The instructions between the label and .size, one per line.
		_, body, ok1 := strings.Cut(src, "\n"+f.Symbol()+":\n")
		body, _, ok2 := strings.Cut(body, "    .size "+f.Symbol())
		if !ok1 || !ok2 {
			t.Errorf("%s: no body between the label and .size", path)
			continue
		}
		var got []string
		for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
			got = append(got, strings.TrimSpace(line))
		}
		var want []string
		for i, p := range f.Params {
			if !p.Wide {
				continue
			}
			op := map[int]string{ParamU32: "srl", ParamI32: "sra"}[p.Kind]
			if op == "" {
				t.Errorf("%s: wide parameter %s is neither t_u32 nor t_i32", f.Decl, p.Name)
			}
			want = append(want, fmt.Sprintf("%s %%o%d, 0, %%o%d", op, i, i))
		}
		if f.RestorerArg > 0 {
			// CP 7.15: the restorer argument the SPARC kernels take.
			for i := len(f.Params) - 1; i >= f.RestorerArg; i-- {
				want = append(want, fmt.Sprintf("mov %%o%d, %%o%d", i, i+1))
			}
			reg := fmt.Sprintf("%%o%d", f.RestorerArg)
			// Position-independent: the sparc64 lanes may build PIE.
			want = append(want, "sethi %pc22(t_os_sys_sigreturn - 8 - 8), "+reg, "or "+reg+", %pc10(t_os_sys_sigreturn - 8 - 4), "+reg,
				"rd %pc, %o5", "add "+reg+", %o5, "+reg)
		}
		want = append(want, fmt.Sprintf("mov %d, %%g1", nr), "ta 0x6d")
		if f.NoReturn {
			want = append(want, "illtrap 0")
		} else {
			want = append(want, "bcc %xcc, 1f", "nop", "sub %g0, %o0, %o0", "1:", "retl", "nop")
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", path, got, want)
		}
		for i, insn := range got {
			if (strings.HasPrefix(insn, "b") || insn == "retl") && (i+1 >= len(got) || got[i+1] != "nop") {
				t.Errorf("%s: %q has no delay slot", path, insn)
			}
		}
		if strings.Contains(src, "ta 0x10") || strings.Contains(src, "%icc") {
			t.Errorf("%s uses the 32-bit trap or condition codes", path)
		}
	}
	// The 32-bit rows are untouched by the new CPU: still ta 0x10.
	for _, f := range Funcs {
		if src := string(read("arch/linux/" + f.Symbol() + ".sparc.S")); !strings.Contains(src, "ta 0x10") || strings.Contains(src, "ta 0x6d") {
			t.Errorf("%s.sparc.S must keep the 32-bit trap", f.Symbol())
		}
	}
	// The hand-written runtime file of the lane (not a thunk): the same trap.
	rt := string(read("arch/linux/t_rt_asm.sparc64.S"))
	if !strings.HasPrefix(rt, "/* @tartarus-asm arch=sparc64 ") || !strings.Contains(rt, "ta 0x6d") ||
		!strings.Contains(rt, "%xcc") || strings.Contains(rt, "ta 0x10") {
		t.Errorf("arch/linux/t_rt_asm.sparc64.S: want the sparc64 stamp, the trap %s and the 64-bit condition codes", "ta 0x6d")
	}
}
