package osgen

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestSparc64Lane (CP 7.13e, CP 8.21b): the 64-bit SPARC rows of the table and
// the one assembly file of the CPU. Every seam function has a linux x sparc64
// syscall row with a hook and a derived number; arch/linux/t_os_sys.sparc64.S
// carries the generic entry t_os_sys_call (the number in %g1, the 64-bit trap
// ta 0x6d, never the 32-bit ta 0x10 or %icc, the carry of %xcc turned into
// -errno), a typed label per seam function, the call numbers in seam order and
// the restorer argument; every branch and return is followed by its delay
// slot; and the generated bindings widen the arguments in C. A host cannot run
// SPARC code; the file runs in the image on qemu-sparc64 and on the sun4u
// kernel (TestOsThunksSparcE2E, TestKernelLanesE2E).
func TestSparc64Lane(t *testing.T) {
	if !slices.Contains(CPUs, "sparc64") || UAPIHeaders["sparc64"] == "" {
		t.Fatal("sparc64 is not a CPU of the table with a UAPI header")
	}
	if slices.Contains(SanCPUs, "sparc64") {
		t.Fatal("the sanitizer hooks stay x86_64: no sanitizer runtime runs on the sparc64 lanes")
	}
	read := func(rel string) []byte { return repoFile(t, rel) }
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
	wantNr := make([]int, 0, len(Funcs))
	seen := map[int]string{}
	for _, f := range Funcs {
		if _, ok := byFunc[f.Decl]; !ok {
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
		wantNr = append(wantNr, nr)
	}

	// The one assembly file of the CPU.
	const path = "arch/linux/t_os_sys.sparc64.S"
	if got := CPUFilePath("linux", "sparc64"); got != path {
		t.Fatalf("CPUFilePath(linux, sparc64) = %s, want %s", got, path)
	}
	src := string(read(path))
	if !strings.HasPrefix(src, "/* @tartarus-asm arch=sparc64 ") {
		t.Errorf("%s: the stamp does not start with the sparc64 stamp", path)
	}
	for _, f := range Funcs {
		if !strings.Contains(src, f.LabelSymbol()+":") {
			t.Errorf("%s: no typed label %s", path, f.LabelSymbol())
		}
	}
	if !strings.Contains(src, "ta 0x6d") {
		t.Errorf("%s: no 64-bit trap ta 0x6d", path)
	}
	if strings.Contains(src, "ta 0x10") || strings.Contains(src, "%icc") {
		t.Errorf("%s uses the 32-bit trap or condition codes", path)
	}

	// The generic entry t_os_sys_call is genericEntry("sparc64"), in order.
	gen, _, err := genericEntry("sparc64")
	if err != nil {
		t.Fatal(err)
	}
	if len(gen) == 0 {
		t.Fatal("genericEntry(sparc64) is empty")
	}
	_, afterCall, ok := strings.Cut(src, "\nt_os_sys_call:")
	if !ok {
		t.Fatalf("%s: no t_os_sys_call label", path)
	}
	// After the labels (lines of only "name:" entries), the entry's
	// argument moves and its branch (with the last load in the delay slot)
	// follow one per line, then the runtime's section, where t_rt_write
	// falls into the one trap (CP 8.21b): genericEntry's instructions split
	// by splitEntry, nothing else.
	moves, trap, err := splitEntry("sparc64", gen)
	if err != nil {
		t.Fatal(err)
	}
	rtWrite, _, err := rtBodies("sparc64")
	if err != nil {
		t.Fatal(err)
	}
	want := append(append([]string{}, moves...), ".section .text.t_rt,\"ax\",@progbits", ".align 4", "t_rt_write:")
	want = append(append(want, rtWrite...), trap...)
	var body []string
	for _, line := range strings.Split(afterCall, "\n") {
		ln := strings.TrimSpace(line)
		if len(body) == 0 && strings.HasSuffix(ln, ":") && !strings.Contains(ln, " ") {
			continue
		}
		if len(body) == 0 && strings.HasSuffix(ln, ":") && (strings.HasPrefix(ln, "t_os_sys_k_") || strings.HasPrefix(ln, "t_kernel_sys_")) {
			continue // packed labels: "a: b: c:"
		}
		body = append(body, ln)
		if len(body) == len(want) {
			break
		}
	}
	if !slices.Equal(body, want) {
		t.Errorf("%s: the generic entry is\n%q\nwant genericEntry(sparc64) split at its trap\n%q", path, body, want)
	}

	// Every branch and every return is followed by its delay slot: an
	// instruction line, never a label.
	lines := strings.Split(src, "\n")
	insnOf := func(line string) string {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "/*") || strings.HasPrefix(s, "*") ||
			strings.HasPrefix(s, ".") || strings.HasPrefix(s, "#") {
			return ""
		}
		for {
			i := strings.Index(s, ":")
			if i <= 0 || strings.ContainsAny(s[:i], " \t,%$") {
				break
			}
			s = strings.TrimSpace(s[i+1:])
		}
		return s
	}
	for i, line := range lines {
		insn := insnOf(line)
		if insn == "" {
			continue
		}
		tok := insn
		if j := strings.IndexAny(insn, " \t"); j >= 0 {
			tok = insn[:j]
		}
		if tok != "retl" && !strings.HasPrefix(tok, "b") {
			continue
		}
		slot := ""
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" {
				continue
			}
			slot = insnOf(lines[j])
			break
		}
		if slot == "" {
			t.Errorf("%s:%d: %q is followed by no delay-slot instruction", path, i+1, insn)
		}
	}

	// t_os_sys_nr holds the sparc64 numbers in seam order.
	_, nrText, ok := strings.Cut(src, "\nt_os_sys_nr:\n")
	if !ok {
		t.Fatalf("%s: no t_os_sys_nr table", path)
	}
	var gotNr []int
	dir := ".word"
	for _, line := range strings.Split(nrText, "\n") {
		ln := strings.TrimSpace(line)
		if ln == "" {
			continue
		}
		if strings.HasSuffix(ln, ":") && !strings.ContainsAny(ln, " \t") {
			break // the next data label: t_os_sys_signo
		}
		fields := strings.Fields(ln)
		if fields[0] != dir {
			t.Errorf("%s: t_os_sys_nr holds %q, want %s lines up to the next label", path, ln, dir)
			break
		}
		for _, v := range strings.Split(strings.Join(fields[1:], " "), ",") {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				t.Fatalf("%s: t_os_sys_nr: %q is not a call number: %v", path, v, err)
			}
			gotNr = append(gotNr, n)
		}
	}
	if !slices.Equal(gotNr, wantNr) {
		t.Errorf("%s: t_os_sys_nr = %v, want the sparc64 numbers in seam order %v", path, gotNr, wantNr)
	}

	// t_os_sys_sa_restorer: the restorer argument SPARC's rt_sigaction takes.
	_, saText, ok := strings.Cut(src, "\nt_os_sys_sa_restorer:\n")
	if !ok {
		t.Fatalf("%s: no t_os_sys_sa_restorer", path)
	}
	saLine := strings.TrimSpace(strings.SplitN(saText, "\n", 2)[0])
	if want := RestorerSymbol() + " - 8"; !strings.HasSuffix(saLine, want) {
		t.Errorf("%s: t_os_sys_sa_restorer is %q, want it to end in %q", path, saLine, want)
	}

	// The 32-bit file is untouched by the new CPU: still ta 0x10.
	sparc := CPUFilePath("linux", "sparc")
	sparcSrc := string(read(sparc))
	if !strings.Contains(sparcSrc, "ta 0x10") || strings.Contains(sparcSrc, "ta 0x6d") {
		t.Errorf("%s must keep the 32-bit trap", sparc)
	}

	// The generated bindings widen in C (CP 8.21b): no shift, a t_i32 sign-
	// extended and a t_u32 zero-extended before the typed label.
	files, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range Funcs {
		src, ok := files[f.BindingPath()]
		if !ok {
			t.Errorf("Generate writes no %s", f.BindingPath())
			continue
		}
		text := string(src)
		body := ""
		if i := strings.LastIndex(text, ")\n{\n"); i >= 0 {
			body = text[i+len(")\n{\n"):]
		} else {
			t.Errorf("%s: no function body", f.BindingPath())
			continue
		}
		for _, p := range f.Params {
			want := ""
			switch p.Kind {
			case ParamI32:
				want = "(t_usys)(t_isys)" + p.Name
			case ParamU32:
				want = "(t_usys)" + p.Name
			}
			if want == "" {
				if p.Wide && p.Kind != ParamPtr {
					t.Errorf("%s: %s: wide parameter %s is neither t_u32 nor t_i32", f.BindingPath(), f.Decl, p.Name)
				}
				continue
			}
			if !strings.Contains(body, want) {
				t.Errorf("%s: no widening cast %q of %s", f.BindingPath(), want, p.Name)
			}
		}
		if strings.Contains(body, "srl") || strings.Contains(body, "sra") {
			t.Errorf("%s: the binding shifts its arguments instead of widening them in C", f.BindingPath())
		}
	}
}
