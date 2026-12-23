//go:build linux

// Command imagetrace runs a command as an ordinary user and lists every file of
// the root file system any of its processes opened or ran (CP 9.13e). The
// kernel reports the opens (fanotify on the root mount), so a file opened by a
// static program, a loader or a slice's own test counts too. Test-only: it is
// mounted into a bounded container that has the capabilities it needs
// (TestImageTrace), and is never part of the image or of a release.
//
// Usage: imagetrace <uid> <out-file> <command> [args...]
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Linux UAPI (linux/fanotify.h).
const (
	fanCloexec        = 0x1
	fanNonblock       = 0x2
	fanUnlimitedQueue = 0x10
	fanMarkAdd        = 0x1
	fanMarkMount      = 0x10
	fanOpen           = 0x20
	fanQOverflow      = 0x4000
	fanOpenExec       = 0x1000
	atFdcwd           = -100
	eventLen          = 24
)

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "imagetrace: "+format+"\n", args...)
	os.Exit(125)
}

func main() {
	if len(os.Args) < 4 {
		die("usage: imagetrace <uid> <out-file> <command> [args...]")
	}
	uid, err := strconv.ParseUint(os.Args[1], 10, 32)
	if err != nil {
		die("uid: %v", err)
	}
	fan, _, errno := syscall.Syscall(syscall.SYS_FANOTIFY_INIT, fanCloexec|fanNonblock|fanUnlimitedQueue, syscall.O_RDONLY|syscall.O_LARGEFILE|syscall.O_CLOEXEC, 0)
	if errno != 0 {
		die("fanotify_init: %v", errno)
	}
	root := []byte("/\x00")
	cwd := atFdcwd
	if _, _, errno := syscall.Syscall6(syscall.SYS_FANOTIFY_MARK, fan, fanMarkAdd|fanMarkMount, fanOpen|fanOpenExec, uintptr(cwd), uintptr(unsafe.Pointer(&root[0])), 0); errno != 0 {
		die("fanotify_mark: %v", errno)
	}
	out, err := os.Create(os.Args[2])
	if err != nil {
		die("%v", err)
	}
	cmd := exec.Command(os.Args[3], os.Args[4:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)}}
	if err := cmd.Start(); err != nil {
		die("%v", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()

	seen := map[string]bool{}
	self := int32(os.Getpid())
	buf := make([]byte, 256<<10)
	// drain reads until the queue is empty.
	drain := func() bool {
		any := false
		for {
			n, err := syscall.Read(int(fan), buf)
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EINTR) {
				return any
			}
			if err != nil {
				die("read events: %v", err)
			}
			if n <= 0 {
				return any
			}
			any = true
			for ev := buf[:n]; len(ev) >= eventLen; {
				size := binary.LittleEndian.Uint32(ev)
				mask := binary.LittleEndian.Uint64(ev[8:])
				fd := int32(binary.LittleEndian.Uint32(ev[16:]))
				pid := int32(binary.LittleEndian.Uint32(ev[20:]))
				if mask&fanQOverflow != 0 {
					die("the kernel dropped events: the trace is not complete")
				}
				if fd < 0 {
					die("an event without a file: the trace is not complete")
				}
				if pid != self {
					path, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(fd)))
					if err != nil {
						die("%v", err)
					}
					seen[path] = true
				}
				_ = syscall.Close(int(fd))
				if size < eventLen || int(size) > len(ev) {
					die("malformed event")
				}
				ev = ev[size:]
			}
		}
	}
	var waitErr error
	for running := true; running; {
		select {
		case waitErr = <-ended:
			running = false
		default:
			if !drain() {
				// Nothing queued: wait for the next event, at most 20 ms.
				var set syscall.FdSet
				set.Bits[fan/64] |= 1 << (fan % 64)
				tv := syscall.Timeval{Usec: 20000}
				_, _ = syscall.Select(int(fan)+1, &set, nil, nil, &tv)
			}
		}
	}
	drain()
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	b.WriteString(strings.Join(paths, "\n"))
	b.WriteByte('\n')
	if _, err := out.Write(b.Bytes()); err != nil {
		die("%v", err)
	}
	if err := out.Close(); err != nil {
		die("%v", err)
	}
	var ee *exec.ExitError
	if errors.As(waitErr, &ee) {
		os.Exit(ee.ExitCode())
	}
	if waitErr != nil {
		die("%v", waitErr)
	}
}
