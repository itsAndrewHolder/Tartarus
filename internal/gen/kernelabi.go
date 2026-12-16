package gen

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 8.21: the Linux kernel ABI numbers of the real-kernel init
// (arch/kernel/t_kernel_init.c). The init includes no C library or OS header
// (Q39b: OS interfaces live only in core/t_os, and the init must not depend
// on t_os, the slice it tests), so its system-call numbers, ioctl requests
// and record layout come from a generated per-lane header,
// include/lanes/<lane>/t_kernel_abi.h, which the L3-kernel gate's -I of the
// lane's include directory selects without any conditional.
//
// The values were measured, never typed from documentation: the doctor gate
// doc-kernel-abi compiles KernelABISource with each kernel lane's own
// compiler and flags to assembly and requires every constant to equal the
// table below.

// KernelABIFile returns the repo-relative path of lane's generated header.
func KernelABIFile(lane string) string {
	return "include/lanes/" + lane + "/t_kernel_abi.h"
}

// KernelABIAnalysisLane is the lane whose numbers the analysis copy
// (include/lanes/analysis/t_kernel_abi.h) carries, so scripts/lint-runtimes.sh
// can parse the init; the values do not matter to the lint.
const KernelABIAnalysisLane = "i386-kernel"

// kernelABIRow is one constant: its enum name, the C expression of the
// image's headers it was measured from, and the measured value per lane.
type kernelABIRow struct {
	Name   string
	Expr   string
	Values map[string]uint64
}

func same(v uint64) map[string]uint64 {
	return map[string]uint64{"i386-kernel": v, "sparc-kernel": v, "sparc64-kernel": v}
}

func i386Sparc(i386, sparc uint64) map[string]uint64 {
	return map[string]uint64{"i386-kernel": i386, "sparc-kernel": sparc, "sparc64-kernel": sparc}
}

// kernelABI is the measured table (doc-kernel-abi keeps it equal to the
// image). sparc and sparc64 agree on every value the init uses.
var kernelABI = []kernelABIRow{
	{"T_KABI_NR_WRITE", "__NR_write", same(4)},
	{"T_KABI_NR_EXIT", "__NR_exit", same(1)},
	{"T_KABI_NR_FORK", "__NR_fork", same(2)},
	{"T_KABI_NR_GETPID", "__NR_getpid", same(20)},
	{"T_KABI_NR_EXECVE", "__NR_execve", i386Sparc(11, 59)},
	{"T_KABI_NR_WAIT4", "__NR_wait4", i386Sparc(114, 7)},
	{"T_KABI_NR_OPEN", "__NR_open", same(5)},
	{"T_KABI_NR_DUP2", "__NR_dup2", i386Sparc(63, 90)},
	{"T_KABI_NR_CLOSE", "__NR_close", same(6)},
	{"T_KABI_NR_IOCTL", "__NR_ioctl", same(54)},
	{"T_KABI_NR_SOCKET", "__NR_socket", i386Sparc(359, 97)},
	{"T_KABI_NR_UNAME", "__NR_uname", i386Sparc(122, 189)},
	{"T_KABI_NR_CHDIR", "__NR_chdir", same(12)},
	{"T_KABI_NR_REBOOT", "__NR_reboot", i386Sparc(88, 55)},
	{"T_KABI_O_WRONLY", "O_WRONLY", same(1)},
	{"T_KABI_AF_INET", "AF_INET", same(2)},
	{"T_KABI_SOCK_DGRAM", "SOCK_DGRAM", same(2)},
	{"T_KABI_SIOCGIFFLAGS", "SIOCGIFFLAGS", same(0x8913)},
	{"T_KABI_SIOCSIFFLAGS", "SIOCSIFFLAGS", same(0x8914)},
	{"T_KABI_TCSBRK", "TCSBRK", i386Sparc(0x5409, 0x20005405)},
	{"T_KABI_REBOOT_MAGIC1", "LINUX_REBOOT_MAGIC1", same(0xfee1dead)},
	{"T_KABI_REBOOT_MAGIC2", "LINUX_REBOOT_MAGIC2", same(0x28121969)},
	{"T_KABI_REBOOT_POWER_OFF", "LINUX_REBOOT_CMD_POWER_OFF", same(0x4321fedc)},
	{"T_KABI_UTSNAME_SIZE", "sizeof(struct utsname)", same(390)},
	{"T_KABI_UTSNAME_FIELD", "sizeof(((struct utsname *)0)->release)", same(65)},
	{"T_KABI_UTSNAME_RELEASE", "(unsigned long)&((struct utsname *)0)->release", same(130)},
	{"T_KABI_UTSNAME_MACHINE", "(unsigned long)&((struct utsname *)0)->machine", same(260)},
}

// KernelABILanes returns the lanes with a kernel row, in registry order.
func KernelABILanes() []lanes.Lane {
	var out []lanes.Lane
	for _, l := range lanes.All() {
		if l.Kernel != nil {
			out = append(out, l)
		}
	}
	return out
}

// KernelABISource is the C file doc-kernel-abi compiles to assembly with a
// kernel lane's compiler: one const unsigned long per row, named
// t_kabi_<index>, whose data directives carry the measured value. Tooling,
// never slice code: it includes the image's OS headers.
func KernelABISource() string {
	var b strings.Builder
	b.WriteString("#include <asm/unistd.h>\n#include <fcntl.h>\n#include <sys/socket.h>\n" +
		"#include <sys/ioctl.h>\n#include <termios.h>\n#include <linux/sockios.h>\n" +
		"#include <linux/reboot.h>\n#include <sys/utsname.h>\n")
	for i, r := range kernelABI {
		fmt.Fprintf(&b, "const unsigned long t_kabi_%d = %s;\n", i, r.Expr)
	}
	return b.String()
}

// directiveBytes maps an assembler data directive to its size in bytes on
// a CPU (".word" is 2 bytes on x86 and 4 on SPARC).
func directiveBytes(d string, big bool) int {
	switch d {
	case ".byte":
		return 1
	case ".half", ".short", ".2byte", ".value":
		return 2
	case ".word":
		if big {
			return 4
		}
		return 2
	case ".long", ".int", ".4byte":
		return 4
	case ".xword", ".quad", ".8byte", ".dword":
		return 8
	}
	return 0
}

// ParseKernelABIAsm reads the assembly of KernelABISource and returns the
// value of each t_kabi_<index> (byte order big or little, as the lane's).
func ParseKernelABIAsm(asm []byte, big bool) (map[int]uint64, error) {
	order := binary.ByteOrder(binary.LittleEndian)
	if big {
		order = binary.BigEndian
	}
	vals := map[int]uint64{}
	cur := -1
	var buf []byte
	flush := func() error {
		if cur >= 0 && len(buf) == 0 {
			return fmt.Errorf("label t_kabi_%d has no data", cur)
		}
		if cur >= 0 {
			pad := make([]byte, 8)
			if big {
				copy(pad[8-len(buf):], buf)
			} else {
				copy(pad, buf)
			}
			vals[cur] = order.Uint64(pad)
		}
		cur, buf = -1, nil
		return nil
	}
	sc := bufio.NewScanner(bytes.NewReader(asm))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "t_kabi_") && strings.HasSuffix(line, ":") {
			if err := flush(); err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(line, "t_kabi_"), ":"))
			if err != nil {
				return nil, fmt.Errorf("label %q: %v", line, err)
			}
			cur = n
			continue
		}
		if cur < 0 {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, " ") {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		size := directiveBytes(f[0], big)
		if size == 0 {
			continue
		}
		if len(f) != 2 {
			// a data directive this parser cannot read must fail, not vanish (a zero value would pass)
			return nil, fmt.Errorf("label t_kabi_%d: unreadable data line %q", cur, strings.TrimSpace(line))
		}
		v, err := strconv.ParseInt(f[1], 0, 64)
		if err != nil {
			u, uerr := strconv.ParseUint(f[1], 0, 64)
			if uerr != nil {
				return nil, fmt.Errorf("t_kabi_%d: value %q: %v", cur, f[1], err)
			}
			v = int64(u)
		}
		chunk := make([]byte, 8)
		order.PutUint64(chunk, uint64(v))
		if big {
			buf = append(buf, chunk[8-size:]...)
		} else {
			buf = append(buf, chunk[:size]...)
		}
		if len(buf) > 8 {
			return nil, fmt.Errorf("t_kabi_%d: more than 8 bytes of data", cur)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return vals, sc.Err()
}

// CheckKernelABI compares the measured values of one lane (from
// ParseKernelABIAsm) with the table and returns one line per difference.
func CheckKernelABI(lane string, measured map[int]uint64) []string {
	var bad []string
	for i, r := range kernelABI {
		want, ok := r.Values[lane]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: no value for lane %s in the table", r.Name, lane))
			continue
		}
		got, ok := measured[i]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s (%s): not found in the compiler's output", r.Name, r.Expr))
			continue
		}
		if got != want {
			bad = append(bad, fmt.Sprintf("%s (%s): lane %s measures %#x, the table says %#x", r.Name, r.Expr, lane, got, want))
		}
	}
	sort.Strings(bad)
	return bad
}

// asCInt writes v as a C int constant with the same low 32 bits (a value
// above INT_MAX, such as LINUX_REBOOT_MAGIC1, becomes negative: the kernel
// compares the 32 bits).
func asCInt(v uint64) string {
	return strconv.FormatInt(int64(int32(uint32(v))), 10)
}

// KernelABIBody returns the text between the include guard lines of the
// header carrying lane's values (src names the lane measured; the analysis
// copy names the lane it borrows).
func KernelABIBody(name, src string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, `
/*
 * Linux kernel ABI numbers of lane %s (CP 8.21), measured from the
 * image's headers with the lane's compiler (internal/gen/kernelabi.go; the
 * doctor gate doc-kernel-abi measures them again). Only the real-kernel
 * init, arch/kernel/t_kernel_init.c, includes this header: it makes these
 * system calls through arch/kernel/t_kernel_sys.<cpu>.S, with no C library
 * or OS header. Each value is a C int with the measured low 32 bits (the
 * kernel compares 32 bits where a value exceeds INT_MAX).
 */
`, src)
	if name != src {
		fmt.Fprintf(&b, "\n/* The %s copy, for the runtime lint only: the values of lane %s. */\n", name, src)
	}
	b.WriteString("\nenum {\n")
	vals := map[string]uint64{}
	for _, r := range kernelABI {
		v, ok := r.Values[src]
		if !ok {
			return "", fmt.Errorf("%w: %s has no value for lane %s", ErrUsage, r.Name, src)
		}
		vals[r.Name] = v
		fmt.Fprintf(&b, "    %s = %s,\n", r.Name, asCInt(v))
	}
	derived, err := utsnameIndexes(vals)
	if err != nil {
		return "", fmt.Errorf("%w: lane %s: %v", ErrUsage, src, err)
	}
	for i, d := range derived {
		sep := ","
		if i == len(derived)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "    %s = %d%s\n", d.name, d.value, sep)
	}
	b.WriteString("};\n")
	return b.String(), nil
}

type derivedABI struct {
	name  string
	value uint64
}

// utsnameIndexes derives the uname record's field count and the indexes of
// its release and machine fields (CP 8.21). The record is an array of equal
// char fields, so the init declares it as char[FIELDS][FIELD] and needs no
// compile-time check: a layout that does not divide evenly is refused here.
func utsnameIndexes(v map[string]uint64) ([]derivedABI, error) {
	for _, n := range []string{"T_KABI_UTSNAME_SIZE", "T_KABI_UTSNAME_FIELD", "T_KABI_UTSNAME_RELEASE", "T_KABI_UTSNAME_MACHINE"} {
		if _, ok := v[n]; !ok {
			return nil, fmt.Errorf("%s is not in the table", n)
		}
	}
	field := v["T_KABI_UTSNAME_FIELD"]
	if field == 0 {
		return nil, fmt.Errorf("uname field size is zero")
	}
	for _, n := range []string{"T_KABI_UTSNAME_SIZE", "T_KABI_UTSNAME_RELEASE", "T_KABI_UTSNAME_MACHINE"} {
		if v[n]%field != 0 {
			return nil, fmt.Errorf("%s = %d is not a multiple of the field size %d", n, v[n], field)
		}
	}
	if v["T_KABI_UTSNAME_RELEASE"] >= v["T_KABI_UTSNAME_SIZE"] || v["T_KABI_UTSNAME_MACHINE"] >= v["T_KABI_UTSNAME_SIZE"] {
		return nil, fmt.Errorf("a uname field lies past the record")
	}
	// struct new_utsname: sysname, nodename, release, version, machine, domainname.
	if v["T_KABI_UTSNAME_SIZE"]/field != 6 || v["T_KABI_UTSNAME_RELEASE"] == v["T_KABI_UTSNAME_MACHINE"] {
		return nil, fmt.Errorf("uname record is %d fields with release and machine at %d and %d, want 6 distinct fields",
			v["T_KABI_UTSNAME_SIZE"]/field, v["T_KABI_UTSNAME_RELEASE"]/field, v["T_KABI_UTSNAME_MACHINE"]/field)
	}
	return []derivedABI{
		{"T_KABI_UTSNAME_FIELDS", v["T_KABI_UTSNAME_SIZE"] / field},
		{"T_KABI_UTSNAME_RELEASE_IDX", v["T_KABI_UTSNAME_RELEASE"] / field},
		{"T_KABI_UTSNAME_MACHINE_IDX", v["T_KABI_UTSNAME_MACHINE"] / field},
	}, nil
}

// KernelABIHeader returns the whole generated t_kernel_abi.h.
func KernelABIHeader(name, src string) (string, error) {
	body, err := KernelABIBody(name, src)
	if err != nil {
		return "", err
	}
	return BannerPrefix + LaneTypesKind + " (lane " + name + "); do not edit. */\n" +
		"#ifndef T_KERNEL_ABI_H\n#define T_KERNEL_ABI_H\n" + body + "\n#endif /* T_KERNEL_ABI_H */\n", nil
}

// KernelABICount is the number of constants in the table.
func KernelABICount() int { return len(kernelABI) }
