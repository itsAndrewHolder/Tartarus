//go:build linux

package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

// Linux UAPI (linux/landlock.h, linux/prctl.h). The syscall numbers are the
// same on every architecture.
const (
	sysLandlockCreateRuleset = 444
	sysLandlockAddRule       = 445
	sysLandlockRestrictSelf  = 446

	landlockRulePathBeneath = 1
	accessExecute           = 1 << 0
	accessReadFile          = 1 << 2
	accessDenied            = accessExecute | accessReadFile

	prSetNoNewPrivs = 38
	oPath           = 0x200000
)

// Domain is a set of files no process started inside it can read or run.
type Domain struct {
	ruleset int
	// held keeps every allowed path open: on an overlay file system the rule
	// belongs to an inode that may be made anew once nothing holds the path.
	held []int
}

// New returns the domain in which every path of denied, and everything below
// it, can be neither read nor run. Landlock only allows, so the ruleset allows
// every neighbour of a denied path on the way up to the root. A path that does
// not exist denies nothing. New fails when the kernel has no Landlock.
func New(denied []string) (*Domain, error) {
	return newDomain("/", denied)
}

func newDomain(root string, denied []string) (*Domain, error) {
	deny, above := map[string]bool{}, map[string]bool{root: true}
	for _, p := range denied {
		p = filepath.Clean(p)
		real, err := filepath.EvalSymlinks(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("confine: %w", err)
		}
		if real != p {
			return nil, fmt.Errorf("confine: %s is reached through a symbolic link (%s)", p, real)
		}
		if p == root || !strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/") {
			return nil, fmt.Errorf("confine: cannot deny %s below %s", p, root)
		}
		deny[p] = true
		for d := filepath.Dir(p); d != root; d = filepath.Dir(d) {
			above[d] = true
		}
	}
	attr := struct{ fs uint64 }{accessDenied}
	fd, _, errno := syscall.Syscall(sysLandlockCreateRuleset, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return nil, fmt.Errorf("confine: Landlock: %w", errno)
	}
	d := &Domain{ruleset: int(fd)}
	syscall.CloseOnExec(d.ruleset)
	dirs := make([]string, 0, len(above))
	for dir := range above {
		if !deny[dir] {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("confine: %w", err)
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if deny[p] || above[p] || e.Type()&os.ModeSymlink != 0 {
				continue // a link's target has its own place in the tree
			}
			if err := d.allow(p); err != nil {
				d.Close()
				return nil, err
			}
		}
	}
	return d, nil
}

func (d *Domain) allow(path string) error {
	fd, err := syscall.Open(path, oPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("confine: %s: %w", path, err)
	}
	d.held = append(d.held, fd)
	// struct landlock_path_beneath_attr is packed: a u64, then an s32.
	var attr [12]byte
	*(*uint64)(unsafe.Pointer(&attr[0])) = accessDenied
	*(*int32)(unsafe.Pointer(&attr[8])) = int32(fd)
	if _, _, errno := syscall.Syscall6(sysLandlockAddRule, uintptr(d.ruleset), landlockRulePathBeneath, uintptr(unsafe.Pointer(&attr[0])), 0, 0, 0); errno != 0 {
		return fmt.Errorf("confine: %s: %w", path, errno)
	}
	return nil
}

// Close releases the domain. Processes already inside stay inside.
func (d *Domain) Close() {
	if d == nil {
		return
	}
	for _, fd := range d.held {
		_ = syscall.Close(fd)
	}
	d.held = nil
	if d.ruleset >= 0 {
		_ = syscall.Close(d.ruleset)
		d.ruleset = -1
	}
}

// do calls f on a thread inside d; every process f starts is inside it too. The
// thread is never used again: its goroutine ends while still locked to it, and
// the runtime then ends the thread.
func (d *Domain) do(f func() error) error {
	if d == nil {
		return f()
	}
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); errno != 0 {
			done <- fmt.Errorf("confine: no_new_privs: %w", errno)
			return
		}
		if _, _, errno := syscall.RawSyscall(sysLandlockRestrictSelf, uintptr(d.ruleset), 0, 0); errno != 0 {
			done <- fmt.Errorf("confine: Landlock: %w", errno)
			return
		}
		done <- f()
	}()
	return <-done
}
