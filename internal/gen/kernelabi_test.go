package gen

import (
	"strings"
	"testing"
)

// TestParseKernelABIAsm (CP 8.21): the measurement parser reads each data
// directive by its size in the lane's byte order (.word is 4 bytes on
// SPARC, 2 on x86; sparc64 GCC writes an unsigned long as eight .byte).
func TestParseKernelABIAsm(t *testing.T) {
	little := "t_kabi_0:\n\t.long\t4\n\t.text\nt_kabi_1:\n\t.long\t-18751827\n"
	got, err := ParseKernelABIAsm([]byte(little), false)
	if err != nil || got[0] != 4 || got[1] != 0xfee1dead {
		t.Fatalf("little: %v %#v", err, got)
	}
	var b strings.Builder
	b.WriteString("t_kabi_0:\n")
	for _, x := range []string{"0", "0", "0", "0", "32", "0", "84", "5"} {
		b.WriteString("\t.byte\t" + x + "\n")
	}
	b.WriteString("t_kabi_1:\n\t.word\t59\n")
	got, err = ParseKernelABIAsm([]byte(b.String()), true)
	if err != nil || got[0] != 0x20005405 || got[1] != 59 {
		t.Fatalf("big: %v %#v", err, got)
	}
}

// TestKernelABITable (CP 8.21): every kernel lane has every value, names
// are unique, and the header writes a value above INT_MAX as the int with
// the same 32 bits.
func TestKernelABITable(t *testing.T) {
	ls := KernelABILanes()
	if len(ls) != 3 {
		t.Fatalf("kernel lanes = %d, want 3", len(ls))
	}
	seen := map[string]bool{}
	for _, r := range kernelABI {
		if seen[r.Name] {
			t.Errorf("duplicate %s", r.Name)
		}
		seen[r.Name] = true
		for _, l := range ls {
			if _, ok := r.Values[l.Name]; !ok {
				t.Errorf("%s: no value for %s", r.Name, l.Name)
			}
		}
	}
	h, err := KernelABIHeader("sparc-kernel", "sparc-kernel")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"T_KABI_REBOOT_MAGIC1 = -18751827,", "T_KABI_TCSBRK = 536892421,", "T_KABI_NR_EXECVE = 59,"} {
		if !strings.Contains(h, want) {
			t.Errorf("header lacks %q", want)
		}
	}
	if bad := CheckKernelABI("i386-kernel", map[int]uint64{}); len(bad) != len(kernelABI) {
		t.Errorf("an empty measurement reports %d differences, want %d", len(bad), len(kernelABI))
	}
}

// TestKernelABIFailsClosed: an unreadable data line, a label without data, a missing uname row and a
// uname record of the wrong shape are errors, never silently dropped values (CP 8.21 review).
func TestKernelABIFailsClosed(t *testing.T) {
	if _, err := ParseKernelABIAsm([]byte("t_kabi_0:\n\t.long 4,5\n"), false); err == nil {
		t.Error("comma-separated data line was accepted")
	}
	if _, err := ParseKernelABIAsm([]byte("t_kabi_0:\nt_kabi_1:\n\t.long 4\n"), false); err == nil {
		t.Error("label without data was accepted")
	}
	if _, err := ParseKernelABIAsm([]byte("t_kabi_0:\n"), false); err == nil {
		t.Error("trailing label without data was accepted")
	}
	ok := map[string]uint64{"T_KABI_UTSNAME_SIZE": 390, "T_KABI_UTSNAME_FIELD": 65,
		"T_KABI_UTSNAME_RELEASE": 130, "T_KABI_UTSNAME_MACHINE": 260}
	if _, err := utsnameIndexes(ok); err != nil {
		t.Fatalf("good uname layout rejected: %v", err)
	}
	for name, mut := range map[string]func(map[string]uint64){
		"missing release": func(m map[string]uint64) { delete(m, "T_KABI_UTSNAME_RELEASE") },
		"five fields":     func(m map[string]uint64) { m["T_KABI_UTSNAME_SIZE"] = 325 },
		"same index":      func(m map[string]uint64) { m["T_KABI_UTSNAME_MACHINE"] = 130 },
	} {
		m := map[string]uint64{}
		for k, v := range ok {
			m[k] = v
		}
		mut(m)
		if _, err := utsnameIndexes(m); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
