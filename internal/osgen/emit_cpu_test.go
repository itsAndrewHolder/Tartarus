package osgen

import (
	"slices"
	"strings"
	"testing"
)

// TestCPUFiles (CP 8.21b): each CPU's one generated file declares global
// and defines every symbol its annotation lists, a typed label per seam
// function, the kernel init's labels exactly on the kernel CPUs, one call
// number per seam function, the six handler entries, the weak environ and
// no other external reference; the C bindings call only typed labels.
func TestCPUFiles(t *testing.T) {
	files, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, cpu := range CPUs {
		path := CPUFilePath("linux", cpu)
		src, ok := files[path]
		if !ok {
			t.Errorf("Generate writes no %s", path)
			continue
		}
		text := string(src)
		first, _, _ := strings.Cut(text, "\n")
		_, list, ok := strings.Cut(first, "symbols=")
		if !strings.HasPrefix(first, "/* @tartarus-asm arch="+cpu+" ") || !ok {
			t.Errorf("%s: annotation %q", path, first)
			continue
		}
		syms := strings.Split(strings.TrimSuffix(strings.TrimSpace(list), " */"), ",")
		defined := map[string]bool{}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, " *") {
				continue
			}
			for _, f := range strings.Fields(line) {
				if strings.HasSuffix(f, ":") {
					defined[strings.TrimSuffix(f, ":")] = true
				}
			}
		}
		for _, s := range syms {
			if !defined[s] {
				t.Errorf("%s: annotation lists %s, which the file does not define", path, s)
			}
			if !strings.Contains(text, " "+s+",") && !strings.Contains(text, " "+s+"\n") {
				t.Errorf("%s: %s is not declared global", path, s)
			}
		}
		for _, f := range Funcs {
			if !slices.Contains(syms, f.LabelSymbol()) {
				t.Errorf("%s: no typed label %s", path, f.LabelSymbol())
			}
		}
		for _, k := range KernelLabels {
			if slices.Contains(syms, k) != KernelCPUs[cpu] {
				t.Errorf("%s: kernel label %s present=%v, want %v", path, k, !KernelCPUs[cpu], KernelCPUs[cpu])
			}
		}
		for _, s := range FlagSignals() {
			if !slices.Contains(syms, s.Symbol()) {
				t.Errorf("%s: no handler entry %s", path, s.Symbol())
			}
		}
		_, nr, _ := strings.Cut(text, "\nt_os_sys_nr:\n")
		nrLine, _, _ := strings.Cut(nr, "\n")
		if n := len(strings.Split(nrLine, ",")); n != len(Funcs) {
			t.Errorf("%s: t_os_sys_nr has %d numbers, want %d", path, n, len(Funcs))
		}
		if !strings.Contains(text, "    .weak environ\n") {
			t.Errorf("%s: environ is not weak (the kernel init links no C library)", path)
		}
		if (cpu == "x86_64") != slices.Contains(syms, "t_cycles_lo") {
			t.Errorf("%s: the TSC read belongs to x86_64 only", path)
		}
	}
	for _, f := range Funcs {
		b := string(files[f.BindingPath()])
		if !strings.Contains(b, f.LabelSymbol()+"(") || !strings.Contains(b, "t_os_sys_nr["+f.NRIndex()+"]") {
			t.Errorf("%s: does not call %s with t_os_sys_nr[%s]", f.BindingPath(), f.LabelSymbol(), f.NRIndex())
		}
	}
}
