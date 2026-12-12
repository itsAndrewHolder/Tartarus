package osgen

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// CP 7.17: the socket option t_os_sock_error reads is SO_ERROR at level
// SOL_SOCKET, whose values differ on SPARC (asm/socket.h) from the generic
// ones x86 takes (asm-generic/socket.h). C may not include a socket header
// in Tier 0, so the getsockopt row's file also holds the CPU's pair as
// t_os_sys_sockopt, as the signal tables hold the signal numbers. Every
// other constant the posix backend passes (AF_INET 2, AF_INET6 10,
// SOCK_STREAM 1, SOCK_DGRAM 2, SHUT_*, MSG_NOSIGNAL, the POLL* bits it
// uses) is the same on every Linux CPU here, and t_os_posix.c names them
// (checked against the C library by TestOsAddrPack and TestOsSockets).

// SockOptDecl is the function whose thunk file holds t_os_sys_sockopt.
const SockOptDecl = "getsockopt"

// SockOptSymbol is the table's name.
const SockOptSymbol = "t_os_sys_sockopt"

// SockOpt is one CPU's SOL_SOCKET and SO_ERROR.
type SockOpt struct {
	SolSocket, SoError uint32
}

// SockOptOf holds every CPU's pair; doc-os-syscalls compares it with the
// image's headers (CheckSockOpt).
var SockOptOf = map[string]SockOpt{
	"x86_64":  {SolSocket: 1, SoError: 4},
	"i386":    {SolSocket: 1, SoError: 4},
	"sparc":   {SolSocket: 0xffff, SoError: 0x1007},
	"sparc64": {SolSocket: 0xffff, SoError: 0x1007},
}

// SocketHeaders maps a CPU to the UAPI header inside the pinned image that
// defines its SOL_SOCKET and SO_ERROR.
var SocketHeaders = map[string]string{
	"x86_64":  "/usr/include/asm-generic/socket.h",
	"i386":    "/usr/include/asm-generic/socket.h",
	"sparc":   "/usr/include/sparc64-linux-gnu/asm/socket.h",
	"sparc64": "/usr/include/sparc64-linux-gnu/asm/socket.h",
}

// sockDefRe matches a `#define SOL_SOCKET <n>` or `#define SO_ERROR <n>`
// line (decimal or hex, a trailing comment allowed).
var sockDefRe = regexp.MustCompile(`^#define[ \t]+(SOL_SOCKET|SO_ERROR)[ \t]+(0x[0-9A-Fa-f]+|[0-9]+)[ \t]*(/\*.*)?$`)

// ParseSockOpt reads SOL_SOCKET and SO_ERROR from a UAPI socket header.
func ParseSockOpt(src []byte) (SockOpt, error) {
	got := map[string]uint32{}
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		m := sockDefRe.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		v, err := strconv.ParseUint(m[2], 0, 32)
		if err != nil {
			return SockOpt{}, fmt.Errorf("%s %q: %w", m[1], m[2], err)
		}
		if _, dup := got[m[1]]; dup {
			return SockOpt{}, fmt.Errorf("%s is defined twice", m[1])
		}
		got[m[1]] = uint32(v)
	}
	for _, name := range []string{"SOL_SOCKET", "SO_ERROR"} {
		if _, ok := got[name]; !ok {
			return SockOpt{}, fmt.Errorf("no plain #define %s", name)
		}
	}
	return SockOpt{SolSocket: got["SOL_SOCKET"], SoError: got["SO_ERROR"]}, nil
}

// CheckSockOpt compares SockOptOf[cpu] with the CPU's UAPI socket header.
func CheckSockOpt(cpu string, src []byte) error {
	want, ok := SockOptOf[cpu]
	if !ok {
		return fmt.Errorf("no socket option entry for cpu %s (osgen.SockOptOf)", cpu)
	}
	got, err := ParseSockOpt(src)
	if err != nil {
		return fmt.Errorf("%s socket header: %w", cpu, err)
	}
	if got != want {
		return fmt.Errorf("%s socket header defines SOL_SOCKET 0x%x and SO_ERROR 0x%x, osgen.SockOptOf says 0x%x and 0x%x",
			cpu, got.SolSocket, got.SoError, want.SolSocket, want.SoError)
	}
	return nil
}

// sockOptTable renders t_os_sys_sockopt of a CPU.
func sockOptTable(cpu string) string {
	d := cpuDataOf[cpu]
	o := SockOptOf[cpu]
	lines := []string{
		fmt.Sprintf("%s 0x%08x /* SOL_SOCKET */", d.word, o.SolSocket),
		fmt.Sprintf("%s 0x%08x /* SO_ERROR */", d.word, o.SoError),
	}
	return dataObject(cpu, ".section .rodata", SockOptSymbol, 4, 8, lines)
}

// sockSeam is the socket part of the seam header.
func sockSeam() string {
	return `
/*
 * Socket options (CP 7.17). SOL_SOCKET and SO_ERROR differ between CPUs, so
 * arch/<os>/t_os_sys_getsockopt.<cpu>.S also holds the CPU's pair: C names
 * no per-CPU constant. Indexes into t_os_sys_sockopt:
 */
enum {
    T_OS_SYS_SOL_SOCKET = 0,
    T_OS_SYS_SO_ERROR = 1,
    T_OS_SYS_SOCKOPT_COUNT = 2
};

/* The CPU's SOL_SOCKET and SO_ERROR. */
extern const t_i32 t_os_sys_sockopt[T_OS_SYS_SOCKOPT_COUNT];
`
}
