package lanes

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestRegistryFileInSync keeps arch/lanes.json equal to the Go registry
// (CP 6.5): shell checks read the file, the build reads the registry.
func TestRegistryFileInSync(t *testing.T) {
	want, err := JSON()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", filepath.FromSlash(RegistryFile))
	if os.Getenv("TARTARUS_UPDATE_LANES") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (regenerate with TARTARUS_UPDATE_LANES=1 go test ./internal/lanes)", RegistryFile, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale: regenerate with TARTARUS_UPDATE_LANES=1 go test ./internal/lanes", RegistryFile)
	}
}

// TestU64BackendRecord: every lane names a backend, and native only on a
// 64-bit unsigned long LP64 lane (the profile cross-check lives in
// internal/gates TestU64BackendProfile).
func TestU64BackendRecord(t *testing.T) {
	native := 0
	for _, l := range All() {
		switch l.U64Backend {
		case U64Pair:
		case U64Native:
			native++
			if l.UnsignedLongBits != 64 || l.DataModel != DataModelLP64 {
				t.Errorf("lane %s claims native t_u64 with %d-bit unsigned long (%s)", l.Name, l.UnsignedLongBits, l.DataModel)
			}
		default:
			t.Errorf("lane %s has unknown u64_backend %q", l.Name, l.U64Backend)
		}
		wantBits := 32
		if l.DataModel == DataModelLP64 {
			wantBits = 64
		}
		if l.UnsignedLongBits != wantBits {
			t.Errorf("lane %s: unsigned_long_bits %d, data model %s says %d", l.Name, l.UnsignedLongBits, l.DataModel, wantBits)
		}
		if got, _ := l.Field("u64_backend"); got != l.U64Backend {
			t.Errorf("lane %s: Field(u64_backend) = %q, record %q", l.Name, got, l.U64Backend)
		}
	}
	if native == 0 {
		t.Error("no lane selects the native t_u64 backend")
	}
}

// TestOSBackendRecord (CP 7.12): every lane names a core/t_os backend;
// uart only on the bare guest lanes whose console is a UART (DOS COM1,
// LEON3 APBUART), posix only on the hosted Linux lanes, and Field resolves
// the os_backend predicate key.
func TestOSBackendRecord(t *testing.T) {
	want := map[string]string{
		LaneAnalysis: OSNone, LaneI386: OSPosix, LaneX8664GCC: OSPosix, LaneX8664Clang: OSPosix,
		LaneX8664Musl: OSPosix, LaneWinLLP64MinGW: OSNone, LaneWinLLP64ClangCL: OSNone,
		LaneDOS16: OSUart, LaneDOS32: OSUart, LaneLeon3Bare: OSUart, LaneSPARCUser: OSPosix,
		LaneSPARCKernel: OSPosix, LaneI386Kernel: OSPosix,
		LaneSPARC64User: OSPosix, LaneSPARC64Kernel: OSPosix,
	}
	seen := map[string]int{}
	for _, l := range All() {
		switch l.OSBackend {
		case OSPosix, OSUart, OSNone:
		default:
			t.Errorf("lane %s has unknown os_backend %q", l.Name, l.OSBackend)
		}
		seen[l.OSBackend]++
		if w, ok := want[l.Name]; !ok || w != l.OSBackend {
			t.Errorf("lane %s: os_backend %q, want %q", l.Name, l.OSBackend, w)
		}
		if got, ok := l.Field("os_backend"); !ok || got != l.OSBackend {
			t.Errorf("lane %s: Field(os_backend) = %q, record %q", l.Name, got, l.OSBackend)
		}
	}
	if len(want) != len(All()) {
		t.Errorf("want table has %d lanes, registry %d", len(want), len(All()))
	}
	for _, b := range []string{OSPosix, OSUart, OSNone} {
		if seen[b] == 0 {
			t.Errorf("no lane selects os_backend %s", b)
		}
	}
}

// TestKernelRecord (CP 7.13d): the real-kernel lanes are exactly the rows
// with a kernel record; each record is complete, each row is a posix lane
// with an emulator and its own trace arch, and no two rows cover the same
// CPU family (risk review Q2: one row per kernel ABI per family; CP 7.13e
// adds the native 64-bit SPARC ABI as its own row, asm_arch sparc64, on the
// kernel image sparc-kernel already boots). The fact "kernel" is the image
// name, "" on every other lane.
func TestKernelRecord(t *testing.T) {
	var names []string
	arch := map[string]string{}
	trace := map[string]string{}
	for _, l := range KernelLanes() {
		names = append(names, l.Name)
		k := l.Kernel
		if k.Image == "" || k.Release == "" || k.Console == "" || len(k.CFlags) == 0 || k.TraceArch == "" || k.BootBudgetS <= 0 {
			t.Errorf("%s: incomplete kernel record %+v", l.Name, *k)
		}
		if !strings.HasPrefix(k.Output, "ttyS") || !strings.HasPrefix(k.Console, "ttyS") {
			t.Errorf("%s: console %q and output %q must be serial ports", l.Name, k.Console, k.Output)
		}
		// A row describes the machine only: no acceleration (KVM), network
		// or device of its own may ride in on its arguments.
		if len(k.Machine) != 4 || k.Machine[0] != "-M" || k.Machine[2] != "-m" {
			t.Errorf("%s: machine arguments %v, want -M <model> -m <megabytes>", l.Name, k.Machine)
		}
		if !strings.HasPrefix(l.Emulator, "qemu-system-") {
			t.Errorf("%s: emulator %q is not a QEMU system emulator", l.Name, l.Emulator)
		}
		if l.OSBackend != OSPosix || l.Emulator == "" || l.AsmArch == "" {
			t.Errorf("%s: a real-kernel lane is a posix lane with an emulator and an asm_arch", l.Name)
		}
		if other, dup := arch[l.AsmArch]; dup {
			t.Errorf("%s and %s both cover the %s family", other, l.Name, l.AsmArch)
		}
		arch[l.AsmArch] = l.Name
		if other, dup := trace[k.TraceArch]; dup {
			t.Errorf("%s and %s share trace arch %q", other, l.Name, k.TraceArch)
		}
		trace[k.TraceArch] = l.Name
		if got, ok := l.Fact("kernel"); !ok || got != k.Image {
			t.Errorf("%s: Fact(kernel) = %q, want %q", l.Name, got, k.Image)
		}
	}
	if got, want := strings.Join(names, ","), LaneSPARCKernel+","+LaneI386Kernel+","+LaneSPARC64Kernel; got != want {
		t.Errorf("KernelLanes() = %s, want %s", got, want)
	}
	for _, l := range All() {
		if l.Kernel != nil {
			continue
		}
		if got, ok := l.Fact("kernel"); !ok || got != "" {
			t.Errorf("%s: Fact(kernel) = %q, %t; want \"\", true", l.Name, got, ok)
		}
	}
}

// TestSparc64Lane (CP 7.13e; risk review Q9): sparc64-user is the hosted
// LP64 big-endian lane with its own gate, and sparc64-kernel is the native
// 64-bit ABI as a row of L3-kernel on the kernel image sparc-kernel already
// boots: no second kernel, the same release and machine, a shared console.
// Both link `.sparc64.S` assembly, carry an os_decls table for every seam
// function, and use the native t_u64 backend their 64-bit unsigned long
// allows.
func TestSparc64Lane(t *testing.T) {
	user, ok := Get(LaneSPARC64User)
	if !ok {
		t.Fatal("no sparc64-user lane")
	}
	kern, ok := Get(LaneSPARC64Kernel)
	if !ok || kern.Kernel == nil {
		t.Fatal("no sparc64-kernel row with a kernel record")
	}
	for _, l := range []Lane{user, kern} {
		want := map[string]string{
			"data_model": DataModelLP64, "endian": EndianBig, "align_faults": AlignFaultsTrap,
			"asm_arch": "sparc64", "arch": "sparc-v9", "toolchain": "sparc64-linux-gnu-gcc",
			"toolchain_source": SourcePinned, "os_backend": OSPosix,
			"u64_backend": U64Native, "unsigned_long_bits": "64", "float_eval": FloatEvalBinary64,
			"sync_backend": SyncPthreads, "mutex_size": "40", "mutex_align": "8",
			"thread_min_stack": "24576",
		}
		for key, w := range want {
			if got, ok := l.Fact(key); !ok || got != w {
				t.Errorf("%s: %s = %q, want %q", l.Name, key, got, w)
			}
		}
		for _, f := range OSDeclFuncs {
			if got, _ := l.Fact(OSDeclFactPrefix + f.Name); got != OSDeclLibc && got != OSDeclThunk {
				t.Errorf("%s: os_decl.%s = %q: no committed arch/%s/os_decls.json row", l.Name, f.Name, got, l.Name)
			}
		}
	}
	if user.Emulator != "qemu-sparc64" || user.Kernel != nil {
		t.Errorf("sparc64-user must run under qemu-sparc64 user mode with no kernel record, got %q, %+v", user.Emulator, user.Kernel)
	}
	if got := ForGate("L3-sparc64-user", false); len(got) != 1 || got[0] != LaneSPARC64User {
		t.Errorf("ForGate(L3-sparc64-user) = %v", got)
	}
	for _, gate := range []string{"L4-asm-check", "L4-size"} {
		if !slices.Contains(ForGate(gate, false), LaneSPARC64User) {
			t.Errorf("%s does not cover sparc64-user", gate)
		}
	}
	if !slices.Contains(ForGate("L3-kernel", false), LaneSPARC64Kernel) {
		t.Error("L3-kernel does not cover sparc64-kernel")
	}

	// The row reuses the sun4u kernel of sparc-kernel through its other ABI.
	s32, ok := Get(LaneSPARCKernel)
	if !ok || s32.Kernel == nil {
		t.Fatal("no sparc-kernel row")
	}
	k, k32 := kern.Kernel, s32.Kernel
	if k.Image != k32.Image || k.Release != k32.Release || !slices.Equal(k.Machine, k32.Machine) || kern.Emulator != s32.Emulator {
		t.Errorf("sparc64-kernel must boot sparc-kernel's kernel on its machine: %+v on %s, want image %s release %s machine %v on %s",
			*k, kern.Emulator, k32.Image, k32.Release, k32.Machine, s32.Emulator)
	}
	if k.Console != k.Output {
		t.Errorf("sun4u registers one serial port: output %q must share console %q", k.Output, k.Console)
	}
	if !slices.Equal(k.CFlags, []string{"-m64"}) || slices.Contains(k32.CFlags, "-m64") {
		t.Errorf("the two SPARC rows must differ in ABI: sparc64-kernel %v, sparc-kernel %v", k.CFlags, k32.CFlags)
	}
	if k.TraceArch == k32.TraceArch || kern.AsmArch == s32.AsmArch {
		t.Errorf("the two SPARC rows must have their own trace arch and asm_arch")
	}
}

// TestThreadMinStackRecord (CP 9.12): independently pins the SPARC POSIX
// 24576 B physical stack minimum, 16384 B on all other POSIX lanes, and 0 on
// non-POSIX lanes.
func TestThreadMinStackRecord(t *testing.T) {
	for _, l := range All() {
		want := 0
		if l.OSBackend == OSPosix {
			if l.AsmArch == "sparc" || l.AsmArch == "sparc64" {
				want = 24576
			} else {
				want = 16384
			}
		}
		if l.ThreadMinStack != want {
			t.Errorf("lane %s: ThreadMinStack = %d, want %d", l.Name, l.ThreadMinStack, want)
		}
	}
}
