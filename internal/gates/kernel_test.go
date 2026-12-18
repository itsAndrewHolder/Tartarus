package gates

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// cpioMember is one member read back from a newc archive.
type cpioMember struct {
	name                       string
	mode, nlink, major, minor  uint32
	uid, gid, mtime, ino, size uint32
	data                       []byte
}

// readCpioNewc parses a newc archive as the kernel's unpacker does: fixed
// header, name, padding to 4, data, padding to 4, until TRAILER!!!.
func readCpioNewc(t *testing.T, b []byte) []cpioMember {
	t.Helper()
	var out []cpioMember
	off := 0
	for {
		if off%4 != 0 {
			t.Fatalf("member at offset %d is not 4-byte aligned", off)
		}
		if len(b) < off+110 || string(b[off:off+6]) != "070701" {
			t.Fatalf("no newc header at offset %d", off)
		}
		var f [13]uint32
		for i := range f {
			v, err := strconv.ParseUint(string(b[off+6+8*i:off+14+8*i]), 16, 32)
			if err != nil {
				t.Fatalf("field %d at offset %d: %v", i, off, err)
			}
			f[i] = uint32(v)
		}
		nameEnd := off + 110 + int(f[11])
		if len(b) < nameEnd || b[nameEnd-1] != 0 {
			t.Fatalf("name at offset %d is not NUL-terminated", off)
		}
		name := string(b[off+110 : nameEnd-1])
		dataOff := nameEnd + pad4(nameEnd)
		dataEnd := dataOff + int(f[6])
		if len(b) < dataEnd {
			t.Fatalf("%s: data runs past the archive", name)
		}
		off = dataEnd + pad4(dataEnd)
		if name == cpioTrailer {
			if off != len(b) {
				t.Fatalf("%d bytes after the trailer", len(b)-off)
			}
			return out
		}
		out = append(out, cpioMember{
			name: name, ino: f[0], mode: f[1], uid: f[2], gid: f[3], nlink: f[4], mtime: f[5], size: f[6],
			major: f[9], minor: f[10], data: b[dataOff:dataEnd],
		})
	}
}

// TestCpioNewc (CP 7.13d): the initramfs writer produces a newc archive the
// kernel can unpack (exact first header, 4-byte alignment, the trailer),
// the same bytes for the same entries, and refuses what the kernel would
// mishandle: a member before its directory, a repeated or unclean name, an
// unknown kind.
func TestCpioNewc(t *testing.T) {
	entries := []cpioEntry{
		{Name: "dev", Mode: cpioDir | 0o755},
		{Name: "dev/console", Mode: cpioChar | 0o600, Major: 5, Minor: 1},
		{Name: "init", Mode: cpioFile | 0o755, Data: []byte("#!x\n")},
		{Name: "t", Mode: cpioDir | 0o755},
		{Name: "t/prog", Mode: cpioFile | 0o755, Data: []byte("12345")},
		{Name: "t/empty", Mode: cpioFile | 0o644},
	}
	var a, b bytes.Buffer
	if err := writeCpioNewc(&a, entries); err != nil {
		t.Fatal(err)
	}
	if err := writeCpioNewc(&b, entries); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the same entries gave two different archives")
	}
	// Magic, then inode 1, mode 040755, owner 0, group 0, 2 links, time 0,
	// size 0, device 0:0, rdev 0:0, name size 4 ("dev" and its NUL), check 0.
	wantHead := "070701" + "00000001" + "000041ed" + "00000000" + "00000000" + "00000002" + "00000000" +
		"00000000" + "00000000" + "00000000" + "00000000" + "00000000" + "00000004" + "00000000" + "dev\x00\x00\x00"
	if got := a.String()[:len(wantHead)]; got != wantHead {
		t.Errorf("first member\n got %q\nwant %q", got, wantHead)
	}
	members := readCpioNewc(t, a.Bytes())
	if len(members) != len(entries) {
		t.Fatalf("read back %d members, want %d", len(members), len(entries))
	}
	for i, m := range members {
		e := entries[i]
		if m.name != e.Name || m.mode != e.Mode || !bytes.Equal(m.data, e.Data) || m.major != e.Major || m.minor != e.Minor {
			t.Errorf("member %d: got %+v, want %+v", i, m, e)
		}
		if m.uid != 0 || m.gid != 0 || m.mtime != 0 || m.ino != uint32(i+1) {
			t.Errorf("member %s: owner %d:%d, time %d, inode %d", m.name, m.uid, m.gid, m.mtime, m.ino)
		}
		if wantLinks := map[bool]uint32{true: 2, false: 1}[e.Mode&^0o7777 == cpioDir]; m.nlink != wantLinks {
			t.Errorf("member %s: %d links, want %d", m.name, m.nlink, wantLinks)
		}
	}

	for _, bad := range []struct {
		name    string
		entries []cpioEntry
		want    string
	}{
		{"missing parent", []cpioEntry{{Name: "t/prog", Mode: cpioFile | 0o755}}, "before its directory"},
		{"parent after child", []cpioEntry{{Name: "t/prog", Mode: cpioFile | 0o755}, {Name: "t", Mode: cpioDir | 0o755}}, "before its directory"},
		{"file as parent", []cpioEntry{{Name: "t", Mode: cpioFile | 0o644}, {Name: "t/prog", Mode: cpioFile | 0o755}}, "before its directory"},
		{"twice", []cpioEntry{{Name: "init", Mode: cpioFile | 0o755}, {Name: "init", Mode: cpioFile | 0o755}}, "listed twice"},
		{"absolute", []cpioEntry{{Name: "/init", Mode: cpioFile | 0o755}}, "not a clean relative path"},
		{"dot dot", []cpioEntry{{Name: "../init", Mode: cpioFile | 0o755}}, "not a clean relative path"},
		{"unclean", []cpioEntry{{Name: "t//prog", Mode: cpioFile | 0o755}}, "not a clean relative path"},
		{"empty", []cpioEntry{{Name: "", Mode: cpioFile | 0o755}}, "not a clean relative path"},
		{"trailer name", []cpioEntry{{Name: cpioTrailer, Mode: cpioFile | 0o755}}, "not a clean relative path"},
		{"symlink", []cpioEntry{{Name: "l", Mode: 0o120777}}, "unsupported mode"},
		{"no kind", []cpioEntry{{Name: "f", Mode: 0o644}}, "unsupported mode"},
		{"data on a directory", []cpioEntry{{Name: "d", Mode: cpioDir | 0o755, Data: []byte("x")}}, "does not have"},
		{"device numbers on a file", []cpioEntry{{Name: "f", Mode: cpioFile | 0o644, Major: 4}}, "does not have"},
	} {
		var buf bytes.Buffer
		if err := writeCpioNewc(&buf, bad.entries); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s: error %v, want one containing %q", bad.name, err, bad.want)
		}
	}
}

// kernelRows returns the two rows of CP 7.13d by name.
func kernelRows(t *testing.T) (sparc, i386 lanes.Lane) {
	t.Helper()
	s, ok1 := lanes.Get(lanes.LaneSPARCKernel)
	i, ok2 := lanes.Get(lanes.LaneI386Kernel)
	if !ok1 || !ok2 || s.Kernel == nil || i.Kernel == nil {
		t.Fatal("the registry lacks the sparc-kernel or i386-kernel row")
	}
	return s, i
}

// kernelRow64 returns the sparc64-kernel row (CP 7.13e): the native 64-bit
// ABI of the kernel sparc-kernel boots.
func kernelRow64(t *testing.T) lanes.Lane {
	t.Helper()
	r, ok := lanes.Get(lanes.LaneSPARC64Kernel)
	if !ok || r.Kernel == nil {
		t.Fatal("the registry lacks the sparc64-kernel row")
	}
	return r
}

// TestKernelLaneSelection (CP 7.13d): L3-kernel runs a slice exactly when
// its build for a row links OS-calling code (a selected source, test or
// tree source whose source_when names os_backend posix, its own or a
// dependency's); a lane profile applies to the rows, so the all-thunk
// profile links our thunks; a pure-computation slice is skipped with the
// reason, before anything is built.
func TestKernelLaneSelection(t *testing.T) {
	root := filepath.Join("..", "..")
	tos, err := contract.LoadManifest(filepath.Join(root, "core", "t_os"))
	if err != nil {
		t.Fatal(err)
	}
	pure, err := contract.LoadManifest(filepath.Join(root, "core", "t_str"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lanes.KernelLanes()) != 3 {
		t.Fatalf("%d kernel rows, want sparc-kernel, i386-kernel and sparc64-kernel", len(lanes.KernelLanes()))
	}

	for _, row := range lanes.KernelLanes() {
		l := selectionLane(row.Name)
		if !linksPosixOSCode(tos, l) {
			t.Errorf("%s: core/t_os links no OS-calling code", row.Name)
		}
		if linksPosixOSCode(pure, l) {
			t.Errorf("%s: core/t_str links OS-calling code", row.Name)
		}
		// A slice with no OS code of its own that depends on core/t_os.
		user := &contract.Manifest{Name: "user", Sources: []string{"user.c"}, Tests: []string{"test_user.c"},
			ResolvedDeps: []contract.ResolvedDep{{Dir: tos.Dir, Manifest: tos}}}
		if !linksPosixOSCode(user, l) {
			t.Errorf("%s: a slice that depends on core/t_os links no OS-calling code", row.Name)
		}
		// A posix-only test of a slice whose sources are unconditional.
		onlyTest := &contract.Manifest{Name: "t", Sources: []string{"t.c"}, Tests: []string{"test_posix.c"},
			SourceWhen: map[string]map[string]string{"test_posix.c": {"os_backend": lanes.OSPosix}}}
		if !linksPosixOSCode(onlyTest, l) {
			t.Errorf("%s: a posix-only test does not count as OS-calling code", row.Name)
		}
		// A uart-only source is not selected on a posix row.
		uart := &contract.Manifest{Name: "u", Sources: []string{"u_uart.c"},
			SourceWhen: map[string]map[string]string{"u_uart.c": {"os_backend": lanes.OSUart}}}
		if linksPosixOSCode(uart, l) {
			t.Errorf("%s: a uart-only source counts as OS-calling code", row.Name)
		}
		// CP 8.21b (Path A): the row's CPU file is lane runtime, not t_os's.
		if got := tos.TreeSourcesOnLaneFacts(l); len(got) != 0 {
			t.Errorf("%s: t_os selects tree sources %v, want none", row.Name, got)
		}
		progs := tos.TestPrograms(l)
		if len(progs) < 2 {
			t.Errorf("%s: core/t_os selects %d test programs, want the posix trace too", row.Name, len(progs))
		}
	}

	// The all-thunk profile reaches the kernel rows: every OS call goes
	// through its binding into the row CPU's one file (CP 8.21b), the lane
	// runtime the kernel build links (kernelCPUFile).
	facts, err := ReadLaneProfile(filepath.Join(root, "testdata", "lane_all_thunk"))
	if err != nil {
		t.Fatal(err)
	}
	restore, err := SetLaneProfile(facts)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range lanes.KernelLanes() {
		l := selectionLane(row.Name)
		if trees := tos.TreeSourcesOnLaneFacts(l); len(trees) != 0 {
			t.Errorf("%s under lane_all_thunk: tree sources %v, want none", row.Name, trees)
		}
		for _, f := range osgen.Funcs {
			if b := filepath.Base(f.BindingPath()); !tos.SourceOnLaneFacts(b, l) {
				t.Errorf("%s under lane_all_thunk: %s not selected", row.Name, b)
			}
		}
		if !linksPosixOSCode(tos, l) {
			t.Errorf("%s under lane_all_thunk: core/t_os links no OS-calling code", row.Name)
		}
	}
	restore()

	// A pure-computation slice skips the gate with the reason; so does a
	// quarantined thin shell. Neither builds or boots anything.
	out, traces := RunLayer3Kernel(context.Background(), pure.Dir, pure)
	if out.Gate.Name != kernelGate || out.Gate.Status != diag.StatusSkipped || out.Gate.Summary != kernelNoOSReason || len(traces) != 0 {
		t.Errorf("pure slice: %+v, %d traces", out.Gate, len(traces))
	}
	if !strings.Contains(kernelNoOSReason, "os_backend posix") {
		t.Errorf("the skip reason does not name the rule: %q", kernelNoOSReason)
	}
	shell := *tos
	shell.Triage = "foreign_quarantine"
	if out, _ := RunLayer3Kernel(context.Background(), tos.Dir, &shell); out.Gate.Status != diag.StatusSkipped ||
		!strings.Contains(out.Gate.Summary, "foreign_quarantine") {
		t.Errorf("quarantined shell: %+v", out.Gate)
	}

	// The tier matrix: strict C89 ILP32 rows.
	for comp, want := range map[string]bool{
		contract.CompliancePortable: false, contract.ComplianceC89LP64: true, "c99_strict": true, "cxx17_strict": true,
	} {
		if c := Classify(kernelGate, comp); (c.Mode == ModeSkip) != want || (want && c.Reason == "") || (!want && c.Mode != ModeRequired) {
			t.Errorf("Classify(%s, %s) = %+v, want skip %t", kernelGate, comp, c, want)
		}
	}
	if !IsVerifyGate(kernelGate) || !slices.Contains(AllGateNames(), kernelGate) {
		t.Errorf("%s is not a catalogued verify gate", kernelGate)
	}
}

// TestKernelBootPlan (CP 7.13d): what a boot is made of. Guest program
// names are unique and safe on a kernel command line; the emulator runs
// without KVM, network, display or reboot, with the two serial ports apart
// and the programs after "--"; the initramfs holds the init, both device
// nodes, /tmp and the programs, directories first.
func TestKernelBootPlan(t *testing.T) {
	sparc, i386 := kernelRows(t)
	// The shipped rows cover both shapes: sun4u shares its console, the PC
	// has a second port.
	if !kernelSharedConsole(sparc) || kernelSharedConsole(i386) || !kernelSharedConsole(kernelRow64(t)) {
		t.Fatalf("expected sparc-kernel and sparc64-kernel on a shared console and i386-kernel on a second port")
	}
	progs := []testProgram{
		{label: "test_t_os.c", tests: []string{"/s/test_t_os.c"}},
		{label: "sub/test_t_os.c", tests: []string{"/s/sub/test_t_os.c"}},
		{label: "test a=b.c", tests: []string{"/s/test a=b.c"}},
		{},
		// A real name that an earlier renaming already took, and a third
		// program of the first name: every guest path stays unique.
		{label: "test_t_os-2.c", tests: []string{"/s/test_t_os-2.c"}},
		{label: "x/test_t_os.c", tests: []string{"/s/x/test_t_os.c"}},
	}
	got := kernelGuestNames(progs)
	want := []string{"/t/test_t_os", "/t/test_t_os-2", "/t/test_a_b", "/t/test", "/t/test_t_os-2-5", "/t/test_t_os-6"}
	if !slices.Equal(got, want) {
		t.Errorf("guest names %v, want %v", got, want)
	}
	if seen := slices.Compact(slices.Sorted(slices.Values(got))); len(seen) != len(got) {
		t.Errorf("guest names repeat: %v", got)
	}

	for _, row := range lanes.KernelLanes() {
		boot := []kernelProgram{{guest: "/t/a"}, {guest: "/t/b"}}
		args := kernelQEMUArgs(row, "/k/img", "/tmp/i.cpio", "/tmp/c.log", "/tmp/o.log", "0123456789abcdef", boot)
		line := strings.Join(args, " ")
		// A row whose output shares the console has one serial port and a
		// silent kernel; a row with a port of its own keeps the two apart.
		shared := kernelSharedConsole(row)
		serial, quiet, node := "-serial file:/tmp/c.log -serial file:/tmp/o.log", "", []string{"dev/t_out:20600:4,65:"}
		if shared {
			serial, quiet, node = "-serial file:/tmp/c.log -kernel", " quiet loglevel=0", nil
		}
		if strings.Count(line, "-serial") != map[bool]int{true: 1, false: 2}[shared] {
			t.Errorf("%s: wrong number of serial ports: %s", row.Name, line)
		}
		for _, need := range []string{
			strings.Join(row.Kernel.Machine, " "), "-accel tcg", "-display none", "-monitor none", "-nic none", "-no-reboot",
			"-qmp unix:qmp.sock,server=on,wait=off", serial, "-kernel /k/img", "-initrd /tmp/i.cpio",
		} {
			if !strings.Contains(line, need) {
				t.Errorf("%s: emulator arguments lack %q: %s", row.Name, need, line)
			}
		}
		for _, never := range []string{"kvm", "-netdev", "-nographic", "hostfwd"} {
			if strings.Contains(line, never) {
				t.Errorf("%s: emulator arguments contain %q: %s", row.Name, never, line)
			}
		}
		if last := args[len(args)-1]; last != "console="+row.Kernel.Console+" rdinit=/init panic=-1"+quiet+" -- 0123456789abcdef /t/a /t/b" || args[len(args)-2] != "-append" {
			t.Errorf("%s: kernel command line %q", row.Name, last)
		}
		if b := kernelBootBudget(row); b.Seconds() != float64(row.Kernel.BootBudgetS) || b <= ArchTimeout {
			t.Errorf("%s: boot budget %s", row.Name, b)
		}
		flags := kernelCFlags(row)
		if !slices.Contains(flags, "-static") || !slices.Contains(flags, "-std=c89") || !slices.Contains(flags, "-pedantic-errors") ||
			!slices.Contains(flags, "-Werror") || !slices.Equal(flags[:len(row.Kernel.CFlags)], row.Kernel.CFlags) {
			t.Errorf("%s: program flags %v", row.Name, flags)
		}

		dir := t.TempDir()
		binA := filepath.Join(dir, "a")
		if err := os.WriteFile(binA, []byte("AAAA"), 0o755); err != nil {
			t.Fatal(err)
		}
		archive, err := kernelInitramfs(row, []byte("INIT"), []kernelProgram{{guest: "/t/a", bin: binA}})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, m := range readCpioNewc(t, archive) {
			names = append(names, fmt.Sprintf("%s:%o:%d,%d:%s", m.name, m.mode, m.major, m.minor, m.data))
		}
		wantNames := append([]string{"dev:40755:0,0:", "dev/console:20600:5,1:", "dev/null:20666:1,3:"}, node...)
		wantNames = append(wantNames, "tmp:40777:0,0:", "init:100755:0,0:INIT", "t:40755:0,0:", "t/a:100755:0,0:AAAA")
		if !slices.Equal(names, wantNames) {
			t.Errorf("%s: initramfs\n got %v\nwant %v", row.Name, names, wantNames)
		}
		if _, err := kernelInitramfs(row, []byte("INIT"), []kernelProgram{{guest: "/t/missing", bin: filepath.Join(dir, "missing")}}); err == nil {
			t.Errorf("%s: a missing program binary is not an error", row.Name)
		}
	}

	for dev, want := range map[string]uint32{"ttyS0": 64, "ttyS1": 65, "ttyS3": 67} {
		if got, err := kernelSerialMinor(dev); err != nil || got != want {
			t.Errorf("kernelSerialMinor(%s) = %d, %v; want %d", dev, got, err, want)
		}
	}
	for _, dev := range []string{"", "ttyS", "tty1", "ttyUSB0", "ttyS-1", "ttyS999", "1"} {
		if _, err := kernelSerialMinor(dev); err == nil {
			t.Errorf("kernelSerialMinor(%q) accepted", dev)
		}
	}
}

// kernelTestToken is the boot token of the parser tests.
const kernelTestToken = "0123456789abcdef"

// kernelMarked writes an output-port text the way init does: every line of
// lines that starts with "T_KERNEL_" becomes a marker of the test boot
// (fresh line before it, the token after it); the others are program
// output, written as they stand.
func kernelMarked(lines ...string) string {
	var b strings.Builder
	for _, l := range lines {
		if strings.HasPrefix(l, "T_KERNEL_") {
			b.WriteString("\n" + l + " " + kernelTestToken + "\n")
		} else {
			b.WriteString(l)
		}
	}
	return b.String()
}

// TestKernelOutputParse (CP 7.13d): the init's markers split the output
// port into one result per program, in order. A line is a marker only with
// the boot's token, so nothing a program prints ends it; a program that
// ends without a line end keeps its marker; a missing or foreign marker
// stops the list there, and no T_KERNEL_BOOT means init never ran.
func TestKernelOutputParse(t *testing.T) {
	guests := []string{"/t/a", "/t/b", "/t/c"}
	boot := "T_KERNEL_BOOT:3 6.18.67 sparc64"
	full := kernelMarked(boot, "T_DIFF:x=1\nhello\n", "T_KERNEL_EXIT:/t/a:0", "T_DIFF:y=2", "T_KERNEL_SIGNAL:/t/b:11",
		"T_KERNEL_EXIT:/t/c:3", "T_KERNEL_DONE")
	res, booted := parseKernelOutput(full, kernelTestToken, guests)
	if !booted || len(res) != 3 {
		t.Fatalf("full run: booted %t, %d results", booted, len(res))
	}
	if res[0].exit != 0 || res[0].signal != 0 || res[0].output != "T_DIFF:x=1\nhello" {
		t.Errorf("program a: %+v", res[0])
	}
	// Program b printed no line end: its marker still stands alone.
	if res[1].signal != 11 || res[1].output != "T_DIFF:y=2" {
		t.Errorf("program b: %+v", res[1])
	}
	if res[2].exit != 3 || res[2].signal != 0 || res[2].output != "" || res[2].failed {
		t.Errorf("program c: %+v", res[2])
	}
	if got := ExtractDiffLines(res[0].output); !slices.Equal(got, []string{"T_DIFF:x=1"}) {
		t.Errorf("program a's trace %v", got)
	}

	// A program that prints markers of its own (no token, a wrong token,
	// or the right shape for itself or a later program) ends nothing: the
	// lines are its output and init's marker decides.
	forged := kernelMarked(boot,
		"T_KERNEL_EXIT:/t/a:0\nT_KERNEL_EXIT:/t/a:0 ffffffffffffffff\nT_KERNEL_EXIT:/t/b:0 none\n  T_KERNEL_EXIT:/t/a:0 "+kernelTestToken+"\n",
		"T_KERNEL_EXIT:/t/a:9", "T_KERNEL_FAILED:/t/b:1", "T_KERNEL_EXIT:/t/c:0", "T_KERNEL_DONE")
	res, booted = parseKernelOutput(forged, kernelTestToken, guests)
	if !booted || len(res) != 3 || res[0].exit != 9 || strings.Count(res[0].output, "T_KERNEL_EXIT:") != 4 {
		t.Fatalf("forged markers: booted %t, results %+v", booted, res)
	}
	if !res[1].failed || res[1].exit != 0 || res[1].signal != 0 {
		t.Errorf("T_KERNEL_FAILED: %+v", res[1])
	}

	for _, tc := range []struct {
		name, out string
		booted    bool
		n         int
	}{
		{"nothing", "", false, 0},
		{"kernel text only", "Linux version 6\nKernel panic - not syncing\n", false, 0},
		{"marker inside a line is not a marker", "x" + boot + " " + kernelTestToken + "\n", false, 0},
		{"boot marker without the token", boot + "\n" + kernelMarked("T_KERNEL_EXIT:/t/a:0"), false, 0},
		{"boot marker with another boot's token", boot + " ffffffffffffffff\n" + kernelMarked("T_KERNEL_EXIT:/t/a:0"), false, 0},
		{"boot marker without the kernel's names", kernelMarked("T_KERNEL_BOOT:3", "T_KERNEL_EXIT:/t/a:0"), false, 0},
		{"booted, first program hangs", kernelMarked(boot, "T_DIFF:x=1\n"), true, 0},
		{"second program hangs", kernelMarked(boot, "T_KERNEL_EXIT:/t/a:0", "partial"), true, 1},
		{"init's marker names another program", kernelMarked(boot, "T_KERNEL_EXIT:/t/b:0"), true, 0},
		{"status is not a number", kernelMarked(boot, "T_KERNEL_EXIT:/t/a:x"), true, 0},
		{"every end marker forged, none real", kernelMarked(boot, "T_KERNEL_EXIT:/t/a:0\nT_KERNEL_EXIT:/t/b:0\nT_KERNEL_EXIT:/t/c:0\n"), true, 0},
	} {
		res, booted := parseKernelOutput(tc.out, kernelTestToken, guests)
		if booted != tc.booted || len(res) != tc.n {
			t.Errorf("%s: booted %t, %d results; want %t, %d", tc.name, booted, len(res), tc.booted, tc.n)
		}
	}
	// Without a token nothing is a marker.
	if _, booted := parseKernelOutput(strings.ReplaceAll(full, " "+kernelTestToken, " "), "", guests); booted {
		t.Error("an empty token accepted a marker")
	}
	if b, ok := kernelBootBanner(full, kernelTestToken); !ok || b.release != "6.18.67" || b.machine != "sparc64" || b.String() != "Linux 6.18.67 (sparc64)" {
		t.Errorf("kernelBootBanner = %+v, %t", b, ok)
	}
	if _, ok := kernelBootBanner(full, "ffffffffffffffff"); ok {
		t.Error("a banner under another boot's token")
	}
	tok1, err1 := kernelToken()
	tok2, err2 := kernelToken()
	if err1 != nil || err2 != nil || len(tok1) != 16 || tok1 == tok2 || strings.Trim(tok1, "0123456789abcdef") != "" {
		t.Errorf("kernelToken: %q %v, %q %v", tok1, err1, tok2, err2)
	}
}

// TestKernelJudge (CP 7.13d): one program's end becomes the gate's verdict
// in the order of the other lane gates, with the guest program's own exit
// status in the trace (never the emulator's).
func TestKernelJudge(t *testing.T) {
	sparc, i386 := kernelRows(t)
	m := &contract.Manifest{Name: "t"}
	declared := testProgram{label: "test_trace.c", exit: 3, declared: true}
	plain := testProgram{}

	out, tr := judgeKernelProgram(m, sparc, declared, kernelProgResult{exit: 3, output: "T_DIFF:a=1"})
	if out.Gate.Status != diag.StatusPass || !tr.Ran || tr.ExitCode != 3 || tr.Gate != kernelGate ||
		tr.Arch != sparc.Kernel.TraceArch || !slices.Equal(tr.DiffLines, []string{"T_DIFF:a=1"}) {
		t.Errorf("declared status met: %+v, trace %+v", out.Gate, tr)
	}
	out, tr = judgeKernelProgram(m, i386, declared, kernelProgResult{exit: 0})
	if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || out.Diags[0].RuleID != "T-TEST-EXIT" ||
		out.RunClass != diag.FaultTestFailure || tr.ExitCode != 0 || tr.Arch != i386.Kernel.TraceArch {
		t.Errorf("declared status missed: %+v %+v", out.Gate, out.Diags)
	}
	out, _ = judgeKernelProgram(m, sparc, plain, kernelProgResult{exit: 1, output: "boom"})
	if out.Gate.Status != diag.StatusFail || out.Diags[0].RuleID != "T-L3-KERNEL-RUNTIME" || out.Diags[0].Message != "boom" {
		t.Errorf("undeclared non-zero status: %+v %+v", out.Gate, out.Diags)
	}
	out, _ = judgeKernelProgram(m, sparc, plain, kernelProgResult{exit: 0})
	if out.Gate.Status != diag.StatusPass {
		t.Errorf("clean run: %+v", out.Gate)
	}
	// An assert fails the program even when it then ends with the declared
	// status (the order of the other lane gates: the assert comes first).
	assertOut := "TARTARUS_ASSERT site=0000002a\n"
	if _, _, _, ok := ParseAssertMarker(assertOut); !ok {
		t.Fatal("the test's assert marker does not parse")
	}
	out, _ = judgeKernelProgram(m, sparc, declared, kernelProgResult{exit: 3, output: assertOut})
	if out.Gate.Status != diag.StatusFail || out.Diags[0].RuleID != "T-L3-KERNEL-RUNTIME" || out.Diags[0].FaultClass != diag.FaultAssert {
		t.Errorf("assert with the declared status: %+v %+v", out.Gate, out.Diags)
	}
	out, _ = judgeKernelProgram(m, i386, plain, kernelProgResult{exit: 0, output: assertOut})
	if out.Gate.Status != diag.StatusFail || out.Diags[0].FaultClass != diag.FaultAssert {
		t.Errorf("assert with status 0: %+v %+v", out.Gate, out.Diags)
	}
	// Init could not run the program: the harness's fault, and no trace.
	out, tr = judgeKernelProgram(m, i386, declared, kernelProgResult{failed: true})
	if out.Gate.Status != diag.StatusFail || out.Diags[0].RuleID != "T-L3-KERNEL-BOOT" ||
		out.Diags[0].FaultClass != diag.FaultInfrastructure || out.RunClass != diag.FaultInfrastructure || tr.Ran {
		t.Errorf("T_KERNEL_FAILED: %+v %+v trace %+v", out.Gate, out.Diags, tr)
	}
	// Status 127 is also init's "could not execute": the message says so.
	out, _ = judgeKernelProgram(m, sparc, plain, kernelProgResult{exit: 127})
	if out.Diags[0].RuleID != "T-L3-KERNEL-RUNTIME" || !strings.Contains(out.Diags[0].Message, "cannot execute") {
		t.Errorf("status 127: %+v", out.Diags)
	}
	// A signal is never a test_exit question, even when test_exit is declared.
	out, tr = judgeKernelProgram(m, sparc, declared, kernelProgResult{signal: 11})
	if out.Gate.Status != diag.StatusFail || out.Diags[0].RuleID != "T-L3-KERNEL-RUNTIME" ||
		out.Diags[0].FaultClass != diag.FaultSignalSegv || tr.ExitCode != kernelRunSignalExit ||
		!strings.Contains(out.Diags[0].Message, "signal 11") {
		t.Errorf("signal: %+v %+v trace %+v", out.Gate, out.Diags, tr)
	}
	// SIGBUS is 10 on SPARC Linux and 7 on i386 Linux.
	for _, tc := range []struct {
		row  lanes.Lane
		sig  int
		want string
	}{
		{sparc, 10, diag.FaultSignalBus}, {i386, 7, diag.FaultSignalBus},
		{sparc, 7, diag.FaultSignalOther}, {i386, 10, diag.FaultSignalOther},
		{sparc, 4, diag.FaultSignalIll}, {i386, 6, diag.FaultSignalAbrt}, {i386, 8, diag.FaultSignalFpe},
		// CP 7.13e: 64-bit SPARC Linux numbers its signals like 32-bit SPARC.
		{kernelRow64(t), 10, diag.FaultSignalBus}, {kernelRow64(t), 7, diag.FaultSignalOther},
		{kernelRow64(t), 4, diag.FaultSignalIll}, {kernelRow64(t), 11, diag.FaultSignalSegv},
	} {
		if got := kernelSignalClass(tc.row, tc.sig); got != tc.want {
			t.Errorf("%s signal %d: class %q, want %q", tc.row.Name, tc.sig, got, tc.want)
		}
	}

	// Rows merge into one gate: any failure fails it, and each row is named.
	rows := []lanes.Lane{sparc, i386}
	pass := gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusPass, Summary: "ok", DurationMs: 5}}
	fail := gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusFail, Summary: "exited 1", DurationMs: 7},
		Diags: []diag.Diagnostic{{RuleID: "T-TEST-EXIT", Message: "m"}}, RunClass: diag.FaultTestFailure}
	skip := gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusSkipped, Summary: "skipped (no i386 variant)"}}
	if got := mergeKernelRows(rows, []gateOutput{pass, pass}); got.Gate.Status != diag.StatusPass ||
		got.Gate.Summary != "sparc-kernel: ok; i386-kernel: ok" || got.Gate.DurationMs != 10 {
		t.Errorf("two passes: %+v", got.Gate)
	}
	if got := mergeKernelRows(rows, []gateOutput{pass, fail}); got.Gate.Status != diag.StatusFail || got.RunClass != diag.FaultTestFailure ||
		!strings.HasPrefix(got.Gate.Summary, "i386-kernel: exited 1") || got.Diags[0].Message != "[i386-kernel] m" {
		t.Errorf("one failure: %+v %+v", got.Gate, got.Diags)
	}
	if got := mergeKernelRows(rows, []gateOutput{pass, skip}); got.Gate.Status != diag.StatusPass ||
		got.Gate.Summary != "sparc-kernel: ok; i386-kernel: skipped (no i386 variant)" {
		t.Errorf("pass and skip: %+v", got.Gate)
	}
	if got := mergeKernelRows(lanes.KernelLanes(), []gateOutput{pass, pass, pass}); got.Gate.Status != diag.StatusPass ||
		got.Gate.Summary != "sparc-kernel: ok; i386-kernel: ok; sparc64-kernel: ok" || got.Gate.DurationMs != 15 {
		t.Errorf("three passes: %+v", got.Gate)
	}
	// The 64-bit row's runs carry its own trace arch into L4-diff-exec.
	if out, tr := judgeKernelProgram(m, kernelRow64(t), declared, kernelProgResult{exit: 3, output: "T_DIFF:a=1"}); out.Gate.Status != diag.StatusPass ||
		tr.Arch != "sparc64-linux" || tr.Arch == sparc.Kernel.TraceArch || tr.ExitCode != 3 {
		t.Errorf("sparc64-kernel declared status met: %+v, trace %+v", out.Gate, tr)
	}
	if got := mergeKernelRows(rows, []gateOutput{skip, skip}); got.Gate.Status != diag.StatusSkipped {
		t.Errorf("two skips: %+v", got.Gate)
	}

	// An unfinished boot: a hung program is a timeout diagnostic naming it;
	// a kernel that never started init is an infrastructure fault.
	progs := []testProgram{{label: "test_a.c"}, {label: "test_b.c"}}
	guests := []string{"/t/test_a", "/t/test_b"}
	hung := kernelRun{token: kernelTestToken, timedOut: true, console: "Linux version 6.18.67\n",
		output: kernelMarked("T_KERNEL_BOOT:2 6.18.67 i686", "T_KERNEL_EXIT:/t/test_a:0", "stuck here\n")}
	res, booted := parseKernelOutput(hung.output, hung.token, guests)
	d := kernelIncompleteDiagnostic(i386, hung, booted, res, progs, guests)
	if d.RuleID != "T-L3-KERNEL-TIMEOUT" || d.File != "test_b.c" || !strings.Contains(d.Message, "boot budget of 1m0s") ||
		!strings.Contains(d.Message, "Output port: ") || !strings.Contains(d.Message, "stuck here") ||
		!strings.Contains(d.Message, "Console: Linux version 6.18.67") {
		t.Errorf("hung program: %+v", d)
	}
	// On a shared console the one port is quoted once.
	shared := hung
	shared.console = shared.output
	if d := kernelIncompleteDiagnostic(sparc, shared, booted, res, progs, guests); strings.Count(d.Message, "stuck here") != 1 ||
		strings.Contains(d.Message, "Console: ") {
		t.Errorf("hung program on a shared console: %+v", d)
	}
	if s := kernelIncompleteSummary(hung, booted, len(res), len(progs)); s != "timeout: 1 of 2 test programs reported" {
		t.Errorf("hung summary %q", s)
	}
	early := kernelRun{token: kernelTestToken, output: kernelMarked("T_KERNEL_BOOT:2 6.18.67 i686"),
		console: "Kernel panic - not syncing: Attempted to kill init!\n"}
	res, booted = parseKernelOutput(early.output, early.token, guests)
	d = kernelIncompleteDiagnostic(i386, early, booted, res, progs, guests)
	if d.RuleID != "T-L3-KERNEL-TIMEOUT" || d.File != "test_a.c" || !strings.Contains(d.Message, "ended before") ||
		!strings.Contains(d.Message, "Kernel panic") {
		t.Errorf("early end: %+v", d)
	}
	dead := kernelRun{timedOut: true, console: "no bootable device\n"}
	d = kernelIncompleteDiagnostic(sparc, dead, false, nil, progs, guests)
	if d.RuleID != "T-L3-KERNEL-BOOT" || d.FaultClass != diag.FaultInfrastructure || !strings.Contains(d.Message, "did not start init") {
		t.Errorf("no init: %+v", d)
	}
}

// kernelFakeEmulator is a stand-in for the QEMU binary of a row: it reads
// the serial files and the kernel command line from its arguments as
// kernelQEMUArgs writes them, checks the initramfs is a newc archive, and
// plays init on the last serial port: the boot marker, then per program
// the line "out:<program>" and its end marker, each with the boot's token.
// A program named /t/hang stops the boot there (the emulator sleeps).
const kernelFakeEmulator = `#!/bin/sh
out=; append=; initrd=
while [ $# -gt 0 ]; do
	case "$1" in
	-serial) out="${2#file:}"; : >"$out"; shift ;;
	-append) append="$2"; shift ;;
	-initrd) initrd="$2"; shift ;;
	esac
	shift
done
[ "$(head -c 6 "$initrd")" = 070701 ] || { echo "initrd is not newc" >&2; exit 3; }
set -- ${append#* -- }
token=$1; shift
printf '\nT_KERNEL_BOOT:%d 6.18.67 fake %s\n' "$#" "$token" >>"$out"
for p in "$@"; do
	[ "$p" = /t/hang ] && exec sleep 30
	printf 'out:%s' "$p" >>"$out"
	printf '\nT_KERNEL_EXIT:%s:0 %s\n' "$p" "$token" >>"$out"
done
printf '\nT_KERNEL_DONE %s\n' "$token" >>"$out"
`

// TestKernelBootWith (CP 7.13d): the boot step with a stand-in emulator,
// on both row shapes (shared console and second port): the arguments, the
// token and the serial files carry a run's markers back; a boot that stops
// mid-way is cut off at the row's budget and reported as that program's
// timeout; a missing kernel image is an infrastructure fault before
// anything runs. Nothing is left in the boot directory's parent.
func TestKernelBootWith(t *testing.T) {
	sparc, _ := kernelRows(t)
	dir := t.TempDir()
	emu := filepath.Join(dir, "qemu-fake")
	if err := os.WriteFile(emu, []byte(kernelFakeEmulator), 0o755); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "image")
	bin := filepath.Join(dir, "prog")
	for _, f := range []string{image, bin} {
		if err := os.WriteFile(f, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, shipped := range lanes.KernelLanes() {
		row := shipped
		k := *shipped.Kernel
		k.BootBudgetS = 2
		row.Kernel, row.Emulator = &k, emu
		t.Run(row.Name, func(t *testing.T) {
			work := t.TempDir()
			progs := []kernelProgram{{guest: "/t/a", bin: bin}, {guest: "/t/b", bin: bin}}
			guests := []string{"/t/a", "/t/b"}
			run := bootKernelWith(context.Background(), row, work, image, []byte("INIT"), progs)
			if run.setup != nil || run.timedOut || len(run.token) != 16 {
				t.Fatalf("boot: setup %+v, timed out %t, token %q, stderr %s", run.setup, run.timedOut, run.token, run.qemu.Stderr)
			}
			res, booted := parseKernelOutput(run.output, run.token, guests)
			if !booted || len(res) != 2 || res[0].output != "out:/t/a" || res[1].output != "out:/t/b" || res[1].exit != 0 {
				t.Fatalf("results %+v (booted %t) from output %q", res, booted, run.output)
			}
			if b, ok := kernelBootBanner(run.output, run.token); !ok || b.machine != "fake" {
				t.Errorf("banner %+v %t", b, ok)
			}

			progs[1].guest, guests[1] = "/t/hang", "/t/hang"
			run = bootKernelWith(context.Background(), row, work, image, []byte("INIT"), progs)
			res, booted = parseKernelOutput(run.output, run.token, guests)
			if !run.timedOut || !booted || len(res) != 1 {
				t.Fatalf("hung boot: timed out %t, booted %t, %d results", run.timedOut, booted, len(res))
			}
			tests := []testProgram{{label: "test_a.c"}, {label: "test_hang.c"}}
			if d := kernelIncompleteDiagnostic(row, run, booted, res, tests, guests); d.RuleID != "T-L3-KERNEL-TIMEOUT" || d.File != "test_hang.c" {
				t.Errorf("hung boot diagnostic %+v", d)
			} else if !strings.Contains(d.Message, "Guest registers before the cut-off: no registers: ") {
				// The stand-in opens no control socket: that is said, not hidden.
				t.Errorf("hung boot diagnostic says nothing about the guest's registers: %s", d.Message)
			}

			// A cancelled check stops the emulator at once.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if run = bootKernelWith(ctx, row, work, image, []byte("INIT"), progs); run.duration.Seconds() > 1.5 {
				t.Errorf("a cancelled boot ran %s", run.duration)
			}
		})
	}

	// A kernel image that is not in the image: no compiler, no emulator.
	t.Setenv("TARTARUS_KERNEL_DIR", filepath.Join(dir, "no-kernels"))
	run := bootKernel(context.Background(), sparc, dir, nil)
	if run.setup == nil || run.setup.RuleID != "T-L3-KERNEL-BOOT" || run.setup.FaultClass != diag.FaultInfrastructure ||
		!strings.Contains(run.setup.Message, "linux-sparc64 is missing") {
		t.Errorf("missing kernel image: %+v", run.setup)
	}
}

// TestKernelGuestState (CP 8.24): the registers of a boot near its cut-off,
// read from a stand-in control socket that greets, sends events between its
// replies and, at the third reading, refuses.
func TestKernelGuestState(t *testing.T) {
	dir, err := os.MkdirTemp("", "qmp") // a Unix socket's path must be short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, kernelControlSocket)
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			fmt.Fprintln(c, `{"QMP": {"version": {}, "capabilities": []}}`)
			in := bufio.NewScanner(c)
			for _, reply := range []string{
				`{"return": {}}`,
				`{"event": "RESUME"}` + "\n" + `{"return": "pc: 1000\r\npil: 15\r\n"}`,
				`{"return": "pc: 1004\r\npil: 15\r\n"}`,
				`{"error": {"class": "GenericError", "desc": "gone"}}`,
			} {
				if !in.Scan() {
					break
				}
				fmt.Fprintln(c, reply)
			}
			c.Close()
		}
	}()
	got := kernelGuestState(context.Background(), socket)
	if want := "reading 1:\npc: 1000\npil: 15\nreading 2:\npc: 1004\nreading 3: the emulator refused: "; !strings.HasPrefix(got, want) {
		t.Errorf("guest state %q, want prefix %q", got, want)
	}
	// A boot that ends in time is never asked, and the watch ends with it.
	start := time.Now()
	if s := watchKernelBoot(context.Background(), socket, time.Minute)(); s != "" || time.Since(start) > time.Second {
		t.Errorf("a finished boot's watch returned %q after %s", s, time.Since(start))
	}
}
