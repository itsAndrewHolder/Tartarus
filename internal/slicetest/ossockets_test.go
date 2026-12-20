package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// osOracleCPUs are the host CPUs a hosted OS oracle runs on: x86_64, and
// i386 where the host links -m32.
var osOracleCPUs = []struct {
	cpu, lane, u64 string
	flags          []string
}{
	{"x86_64", lanes.LaneX8664GCC, "t_u64_native.c", nil},
	{"i386", lanes.LaneI386, "t_u64_pair.c", []string{"-m32"}},
}

// runOsOracle builds testdata/<oracle> with gnu99 flags, the lane's include
// directory and the extra inputs, runs it, and requires the line
// T_DIFF:<tag>_mismatches=0.
func runOsOracle(t *testing.T, oracle, tag string, inputs func(cpu, u64 string) []string) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the oracle needs a Linux x86_64 host")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	for _, tc := range osOracleCPUs {
		dir := t.TempDir()
		bin := filepath.Join(dir, tag+"_"+tc.cpu)
		args := append([]string{}, tc.flags...)
		for _, f := range osHostFlags("gnu99") {
			if strings.HasSuffix(f, filepath.Join("lanes", lanes.LaneX8664GCC)) {
				f = "-I" + filepath.Join(f64Repo, "include", "lanes", tc.lane)
			}
			args = append(args, f)
		}
		args = append(args, filepath.Join("testdata", oracle))
		args = append(args, inputs(tc.cpu, tc.u64)...)
		args = append(args, "-o", bin)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			cancel()
			if tc.flags != nil {
				skipIfHostLacksM32(t, out)
			}
			t.Fatalf("%s: build the oracle: %v\n%s", tc.cpu, err, out)
		}
		cmd := exec.CommandContext(ctx, bin)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil || !strings.Contains(string(out), "T_DIFF:"+tag+"_mismatches=0") {
			t.Fatalf("%s: the %s oracle disagreed with libc (%v):\n%s", tc.cpu, tag, err, out)
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		t.Logf("%s: %s", tc.cpu, lines[len(lines)-2])
	}
}

// TestOsAddrPack (CP 7.17): t_os_addr_v4, t_os_addr_v6, t_os_addr_pack and
// t_os_addr_unpack (core/t_os/t_os.c, the C every backend compiles) against
// the C library's sockaddr_in and sockaddr_in6: AF_INET, AF_INET6 and the
// record sizes, packed bytes equal to libc's for a table of IPv4 and IPv6
// addresses, libc's bytes unpacked back, and the refusals of a short record
// and a foreign family (testdata/os_addr_oracle.c). L5 proves the round trip
// for every address; this pins the layout to the kernel's.
func TestOsAddrPack(t *testing.T) {
	runOsOracle(t, "os_addr_oracle.c", "os_addr", func(cpu, u64 string) []string {
		return []string{
			filepath.Join(f64Repo, "core", "t_os", "t_os.c"),
			filepath.Join(f64Repo, "core", "t_os", "t_os_none.c"),
			filepath.Join(f64Repo, "core", "t_u64", u64),
			filepath.Join(f64Repo, "include", "tartarus_runtime.c"),
			filepath.Join(f64Repo, "include", "tartarus_rt_assert.c"),
			filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+cpu+".S"),
		}
	})
}

// TestOsSockets (CP 7.17): the socket calls have no libc path in the seam
// (Tier 0 includes no socket header), so their thunks and the per-CPU
// SOL_SOCKET and SO_ERROR table get a hosted oracle,
// testdata/os_socket_oracle.c, which links the .S files straight from
// arch/linux (fcntl and poll too) and mixes them with the C library on the
// host's loopback: the constants t_os_posix.c names, a TCP connection
// between a thunk listener and a nonblocking libc client (poll, SO_ERROR,
// accept4's peer, echo both ways, PIPE after shutting down sending, end of
// stream), refused connects blocking and nonblocking, a UDP datagram and
// its echo with the sender's address, a poll that times out and EBADF.
func TestOsSockets(t *testing.T) {
	t.Run("loopback_tcp_udp_refused", func(t *testing.T) {
		runOsOracle(t, "os_socket_oracle.c", "os_socket", func(cpu, _ string) []string {
			// CP 8.21b: each call's generated C binding and the CPU's one
			// file (the entry, the socket option table and the runtime).
			out := []string{filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+cpu+".S")}
			for _, stem := range []string{"socket", "bind", "listen", "accept4", "connect", "sendto",
				"recvfrom", "shutdown", "getsockopt", "fcntl", "poll"} {
				out = append(out, filepath.Join(f64Repo, "core", "t_os", "t_os_sys_"+stem+"_sys.c"))
			}
			return out
		})
	})
}
