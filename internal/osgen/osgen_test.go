package osgen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const repoRoot = "../.."

// TestRegenerationIsClean (CP 7.13): regenerating the seam header, the libc
// wrappers, the thunks and the port-kit rows from the committed table and
// numbers changes nothing, and no stale generated file is left.
func TestRegenerationIsClean(t *testing.T) {
	files, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range SortedPaths(files) {
		got, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(p)))
		if err != nil {
			t.Errorf("%s: %v (run go generate ./internal/osgen)", p, err)
			continue
		}
		if !bytes.Equal(got, files[p]) {
			t.Errorf("%s differs from its regeneration (edited by hand? run go generate ./internal/osgen)", p)
		}
	}
	owned, err := Owned(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range owned {
		if _, ok := files[p]; !ok {
			t.Errorf("%s looks generated but no table row makes it (run go generate ./internal/osgen)", p)
		}
	}
	// The numbers are re-derived in the image by doc-os-syscalls; the host's
	// own x86_64 header, when present, must agree too (a stable kernel ABI).
	// Debian-style hosts keep it under the multiarch path, others under
	// /usr/include/asm (review A4); a host with neither says so.
	var host []byte
	for _, p := range []string{UAPIHeaders["x86_64"], "/usr/include/asm/unistd_64.h"} {
		if b, err := os.ReadFile(p); err == nil {
			host = b
			break
		}
	}
	if host == nil {
		t.Log("no host x86_64 UAPI header: the numbers are checked only by the doctor probe doc-os-syscalls")
	} else {
		rows := mustRows(t)
		var x []Row
		for _, r := range rows {
			if r.CPU == "x86_64" {
				x = append(x, r)
			}
		}
		var hostSig []byte
		for _, p := range []string{SignalHeaders["x86_64"], "/usr/include/asm/signal.h"} {
			if b, err := os.ReadFile(p); err == nil {
				hostSig = b
				break
			}
		}
		if hostSig == nil {
			t.Skip("no host x86_64 UAPI signal header")
		}
		derived, err := DeriveNumbers(x, func(string) ([]byte, error) { return host, nil },
			func(string) ([]byte, error) { return hostSig, nil })
		if err != nil {
			t.Fatal(err)
		}
		nums := mustNumbers(t)
		for _, d := range derived {
			if !slices.Contains(nums, d) {
				t.Errorf("host UAPI header gives %s %s %s = %d, %s disagrees", d.OS, d.CPU, d.Target, d.N, NumbersPath)
			}
		}
	}
}

// TestSeamMatchesOSDecls (CP 7.13): the seam has one function per os_decl
// name in table order, and the table's CPUs are exactly the posix lanes'
// asm_arch tokens, each with a syscall row for every function.
func TestSeamMatchesOSDecls(t *testing.T) {
	if len(Funcs) != len(lanes.OSDeclFuncs) {
		t.Fatalf("%d seam functions, %d os_decl functions", len(Funcs), len(lanes.OSDeclFuncs))
	}
	for i, f := range lanes.OSDeclFuncs {
		if Funcs[i].Decl != f.Name {
			t.Errorf("seam function %d is %s, os_decl function %d is %s", i, Funcs[i].Decl, i, f.Name)
		}
	}
	posixCPUs := map[string]bool{}
	for _, l := range lanes.All() {
		if l.OSBackend == lanes.OSPosix {
			posixCPUs[l.AsmArch] = true
		}
	}
	for _, c := range CPUs {
		if !posixCPUs[c] {
			t.Errorf("table CPU %s is the asm_arch of no posix lane", c)
		}
	}
	rows := mustRows(t)
	for c := range posixCPUs {
		if !slices.Contains(CPUs, c) {
			t.Errorf("posix lane CPU %s has no table rows", c)
		}
		for _, f := range Funcs {
			if !slices.ContainsFunc(rows, func(r Row) bool { return r.CPU == c && r.Func == f.Decl && r.Kind == KindSyscall }) {
				t.Errorf("no linux %s %s syscall row", c, f.Decl)
			}
		}
	}
}

// TestParseTable: every kind parses, and malformed rows are refused.
func TestParseTable(t *testing.T) {
	good := "# c\n\nlinux x86_64 write syscall write write\nlinux i386 fp_get regop x87_mxcsr_read\nlinux sparc sig_usr1 handler flag SIGUSR1\n" +
		"linux sparc sig_pipe handler ignore SIGPIPE\nlinux sparc sigreturn handler restorer rt_sigreturn\n"
	rows, err := ParseTable([]byte(good))
	if err != nil || len(rows) != 5 {
		t.Fatalf("rows %v err %v", rows, err)
	}
	if rows[0].Hook != "write" || rows[1].Hook != "" || rows[2].Hook != "" {
		t.Fatalf("hooks %q %q %q: only a syscall row has one", rows[0].Hook, rows[1].Hook, rows[2].Hook)
	}
	if rows[2].Kernel != "SIGUSR1" || rows[2].NumberName() != "SIGUSR1" || rows[4].NumberName() != "rt_sigreturn" ||
		rows[1].Numbered() || !rows[0].Numbered() || rows[3].HasFile() || !rows[2].HasFile() {
		t.Fatalf("handler rows %+v", rows[2:])
	}
	for _, bad := range []string{
		"linux x86_64 write syscall",                                                     // 4 fields
		"linux x86_64 write syscall write",                                               // no hook (CP 7.13c)
		"linux x86_64 write syscall write write extra",                                   // 7 fields
		"linux x86_64 write syscall write Write",                                         // hook not a hook name
		"linux i386 fp_get regop x87_mxcsr_read x87_mxcsr_read",                          // a hook on a regop row
		"linux i386 pause regop pause",                                                   // not a regop of the model (CP 7.16)
		"linux x86_64 fp_get regop fsr_read",                                             // another CPU's sequence
		"linux sparc fp_set regop fsr_read",                                              // fp_get's sequence on fp_set
		"darwin x86_64 write syscall write write",                                        // unknown os
		"linux aarch64 write syscall write write",                                        // no lane
		"linux x86_64 write sysenter write",                                              // unknown kind
		"linux x86_64 nosuch syscall nosuch nosuch",                                      // no seam function
		"linux x86_64 h handler body",                                                    // 5 fields on a handler row
		"linux x86_64 sig_usr1 handler body SIGUSR1",                                     // unknown handler target
		"linux x86_64 sig_usr1 handler flag SIGUSR2",                                     // kernel name not the model's
		"linux x86_64 sig_pipe handler flag SIGPIPE",                                     // PIPE has no flag body
		"linux x86_64 sig_usr1 handler ignore SIGUSR1",                                   // USR1 has one
		"linux x86_64 sig_quit handler flag SIGQUIT",                                     // not in the model
		"linux x86_64 sigreturn handler restorer sigreturn",                              // restorer named wrong
		"linux x86_64 write syscall 1write write",                                        // target not an identifier
		"linux x86_64 write syscall write write\nlinux x86_64 write syscall write write", // duplicate
	} {
		if _, err := ParseTable([]byte(bad)); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// TestGenerateRegopRowsInOrder (CP 7.16; was TestGenerateRefusesUnemittedKinds
// until regop rows had an emitter): every CPU needs exactly the model's
// regop rows, fp_get then fp_set; a missing or extra one stops Generate.
func TestGenerateRegopRowsInOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(string) string
	}{
		{"missing", func(s string) string {
			return strings.Replace(s, "linux  sparc   fp_set        regop    fsr_write\n", "", 1)
		}},
		{"swapped", func(s string) string {
			s = strings.Replace(s, "linux  i386    fp_get        regop    x87_mxcsr_read\n", "", 1)
			return strings.Replace(s, "linux  i386    fp_set        regop    x87_mxcsr_write\n",
				"linux  i386    fp_set        regop    x87_mxcsr_write\nlinux  i386    fp_get        regop    x87_mxcsr_read\n", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, p := range []string{TablePath, NumbersPath, HooksPath, PortKitPath, SliceDir + "/tartarus.json"} {
				raw, err := os.ReadFile(filepath.Join(repoRoot, p))
				if err != nil {
					t.Fatal(err)
				}
				if p == TablePath {
					edited := tc.edit(string(raw))
					if edited == string(raw) {
						t.Fatal("the edit matched no row")
					}
					raw = []byte(edited)
				}
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, p), raw, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Generate(root); err == nil || !strings.Contains(err.Error(), "regop row") {
				t.Fatalf("Generate: %v, want a regop row error", err)
			}
		})
	}
}

// TestFPBitsTable (CP 7.16): each CPU's bit table is consistent: four
// distinct rounding values inside the field mask, five distinct flag bits
// outside it, one bit each, and a flush-to-zero bit that is no other's.
func TestFPBitsTable(t *testing.T) {
	for _, cpu := range CPUs {
		b, ok := FPBitsOf[cpu]
		if !ok {
			t.Fatalf("%s: no FP bit table", cpu)
		}
		// The exact words (review): MXCSR (Intel SDM vol. 1) on x86_64 and
		// i386, FSR (SPARC V8/V9 architecture manuals) on SPARC, in the
		// order nearest, down, up, zero, mask, inexact, underflow, overflow,
		// divzero, invalid, flush-to-zero.
		want := map[string][]uint32{
			"x86_64":  {0x0, 0x2000, 0x4000, 0x6000, 0x6000, 0x20, 0x10, 0x08, 0x04, 0x01, 0x8000},
			"i386":    {0x0, 0x2000, 0x4000, 0x6000, 0x6000, 0x20, 0x10, 0x08, 0x04, 0x01, 0x8000},
			"sparc":   {0x0, 0xC0000000, 0x80000000, 0x40000000, 0xC0000000, 0x20, 0x80, 0x100, 0x40, 0x200, 0},
			"sparc64": {0x0, 0xC0000000, 0x80000000, 0x40000000, 0xC0000000, 0x20, 0x80, 0x100, 0x40, 0x200, 0},
		}[cpu]
		if !slices.Equal(b.Words(), want) {
			t.Errorf("%s: table %#x, want %#x", cpu, b.Words(), want)
		}
		seen := map[uint32]bool{}
		for _, v := range b.Round {
			if v&^b.RoundMask != 0 || seen[v] {
				t.Errorf("%s: rounding value %#x outside the mask %#x or repeated", cpu, v, b.RoundMask)
			}
			seen[v] = true
		}
		var all uint32
		for _, f := range b.Flags {
			if f == 0 || f&(f-1) != 0 || f&b.RoundMask != 0 || all&f != 0 {
				t.Errorf("%s: flag bit %#x not one free bit", cpu, f)
			}
			all |= f
		}
		if b.FTZ != 0 && (b.FTZ&(b.FTZ-1) != 0 || b.FTZ&(all|b.RoundMask) != 0) {
			t.Errorf("%s: flush-to-zero bit %#x", cpu, b.FTZ)
		}
		if _, ok := regopTargets[cpu]; !ok {
			t.Errorf("%s: no regop sequences", cpu)
		}
	}
}

// TestFPEnumMatchesModel (CP 7.16, review): the seam header's indexes into
// t_os_sys_fp_bits are the model's, and t_os.h's t_os_fp_round_t and
// the T_OS_FP_INEXACT..INVALID constants list the modes and flags in the table's order, so C reads
// the word the generator wrote for each.
func TestFPEnumMatchesModel(t *testing.T) {
	seam := string(SeamHeader("0"))
	for _, want := range []string{
		fmt.Sprintf("T_OS_SYS_FP_ROUND = %d,", fpRoundIdx),
		"T_OS_SYS_FP_ROUND_COUNT = 4,",
		fmt.Sprintf("T_OS_SYS_FP_ROUND_MASK = %d,", fpRoundMaskIdx),
		fmt.Sprintf("T_OS_SYS_FP_FLAG = %d,", fpFlagIdx),
		"T_OS_SYS_FP_FLAG_COUNT = 5,",
		fmt.Sprintf("T_OS_SYS_FP_FTZ = %d,", fpFTZIdx),
		fmt.Sprintf("T_OS_SYS_FP_BITS_COUNT = %d", FPBitsCount),
	} {
		if !strings.Contains(seam, want) {
			t.Errorf("seam header lacks %q", want)
		}
	}
	if fpRoundIdx+4 != fpRoundMaskIdx || fpRoundMaskIdx+1 != fpFlagIdx || fpFlagIdx+5 != fpFTZIdx || fpFTZIdx+1 != FPBitsCount {
		t.Errorf("index layout %d %d %d %d %d", fpRoundIdx, fpRoundMaskIdx, fpFlagIdx, fpFTZIdx, FPBitsCount)
	}
	h, err := os.ReadFile(filepath.Join(repoRoot, SliceDir, "t_os.h"))
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range []string{"NEAREST", "DOWN", "UP", "ZERO"} {
		if want := fmt.Sprintf("T_OS_FP_%s = %d", m, i); !strings.Contains(string(h), want) {
			t.Errorf("t_os.h lacks %q", want)
		}
	}
	for i, f := range []string{"INEXACT", "UNDERFLOW", "OVERFLOW", "DIVZERO", "INVALID"} {
		if want := fmt.Sprintf("T_OS_FP_%s = %d", f, 1<<i); !strings.Contains(string(h), want) {
			t.Errorf("t_os.h lacks %q", want)
		}
	}
}

// TestDeriveNumbers: numbers come from #define __NR_ lines; a missing one
// is an error, and a stale numbers file is refused.
func TestDeriveNumbers(t *testing.T) {
	rows := []Row{{OS: "linux", CPU: "x86_64", Func: "write", Kind: KindSyscall, Target: "write", Line: 1},
		{OS: "linux", CPU: "x86_64", Func: "_exit", Kind: KindSyscall, Target: "exit_group", Line: 2}}
	hdr := []byte("#ifndef X\n#define __NR_write 1\n#define __NR_exit_group 231\n#define __NR_x (__NR_y + 1)\n#endif\n")
	nums, err := DeriveNumbers(rows, func(string) ([]byte, error) { return hdr, nil }, nil)
	if err != nil || len(nums) != 2 || nums[0].N != 1 || nums[1].N != 231 {
		t.Fatalf("nums %v err %v", nums, err)
	}
	back, err := ParseNumbers(RenderNumbers(nums))
	if err != nil || !slices.Equal(back, nums) {
		t.Fatalf("round trip %v err %v", back, err)
	}
	if _, err := DeriveNumbers(rows, func(string) ([]byte, error) { return []byte("#define __NR_write 1\n"), nil }, nil); err == nil {
		t.Error("missing __NR_exit_group derived")
	}
	if _, err := numbersFor(rows, nums[:1]); err == nil {
		t.Error("stale numbers accepted")
	}
}

func mustRows(t *testing.T) []Row {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, TablePath))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseTable(raw)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func mustNumbers(t *testing.T) []Number {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, NumbersPath))
	if err != nil {
		t.Fatal(err)
	}
	nums, err := ParseNumbers(raw)
	if err != nil {
		t.Fatal(err)
	}
	return nums
}

// TestSignalEnumMatchesModel (CP 7.15, review A6): t_os.h's t_os_signal_t
// lists the model's signals in order (T_OS_SIG_<name> = index, the generated
// tables' order), and t_os.c's counts are the model's.
func TestSignalEnumMatchesModel(t *testing.T) {
	h, err := os.ReadFile(filepath.Join(repoRoot, SliceDir, "t_os.h"))
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range Signals {
		want := fmt.Sprintf("T_OS_SIG_%s = %d", strings.TrimPrefix(s.Kernel, "SIG"), i)
		if !strings.Contains(string(h), want) {
			t.Errorf("t_os.h lacks %q", want)
		}
	}
	if n := strings.Count(string(h), "    T_OS_SIG_"); n != len(Signals) {
		t.Errorf("t_os.h has %d T_OS_SIG_ values, the model %d", n, len(Signals))
	}
	c, err := os.ReadFile(filepath.Join(repoRoot, SliceDir, "t_os.c"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("enum { OS_SIG_COUNT = %d, OS_SIG_WATCHABLE = %d };", len(Signals), len(FlagSignals()))
	if !strings.Contains(string(c), want) {
		t.Errorf("t_os.c lacks %q", want)
	}
}
