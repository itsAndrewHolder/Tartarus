// Package osgen generates core/t_os's OS-call seam (CP 7.13, Q39 leftover 2):
// from arch/os/syscalls.tbl and the generated arch/os/syscall_numbers.tbl it
// writes the seam header core/t_os/t_os_sys.h, one libc wrapper per function
// (core/t_os/t_os_sys_<fn>_libc.c, for lanes whose headers declare the
// function under strict C89), one isolated assembly thunk per (OS, CPU,
// function) (arch/<os>/t_os_sys_<fn>.<cpu>.S, for lanes whose table marks
// the function thunk) and the thunks' rows in docs/port-kit.md. CP 7.13c:
// it also writes, per thunk a sanitizer lane can link, the harness-side
// wrapper arch/<os>/san/t_os_sys_<fn>_san.c that calls the thunk between
// compiler-rt's system-call hooks (hooks.go). CP 7.15: handler rows add the
// signal handler bodies, the restorer and the per-CPU signal tables
// (handlers.go), and the seam's signal section. Output is
// byte-deterministic: table order, no map iteration.
//
//go:generate go run ./gen
package osgen

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Repository paths, relative to the repository root.
const (
	TablePath      = "arch/os/syscalls.tbl"
	NumbersPath    = "arch/os/syscall_numbers.tbl"
	HooksPath      = "arch/os/syscall_hooks.tbl"
	SeamHeaderPath = "core/t_os/t_os_sys.h"
	SliceDir       = "core/t_os"
	PortKitPath    = "docs/port-kit.md"
)

// Row kinds. Syscall rows have an emitter since CP 7.13, handler rows since
// CP 7.15 (handlers.go) and regop rows since CP 7.16 (regops.go).
const (
	KindSyscall = "syscall"
	KindRegop   = "regop"
	KindHandler = "handler"
)

// OSes and CPUs a row may name. The CPUs are the asm_arch tokens of the
// posix lanes (x86_64-gcc/-clang/-musl, i386-gcc, sparc-user and, from
// CP 7.13e, sparc64-user): no aarch64 or riscv64 row until a lane exists
// (Andrew's ruling on CP 7.13).
var (
	OSes = []string{"linux"}
	CPUs = []string{"x86_64", "i386", "sparc", "sparc64"}
)

// Handler row targets (CP 7.15). flag: a generated body that stores 1 into
// the flag word registered for the signal; ignore: no body, the signal can
// only be ignored, restored or raised; restorer: the code the kernel returns
// into after a handler, which also holds the CPU's signal tables.
const (
	TargetFlag     = "flag"
	TargetIgnore   = "ignore"
	TargetRestorer = "restorer"
)

// handlerTargets are the handler bodies a handler row may name.
var handlerTargets = []string{TargetFlag, TargetIgnore, TargetRestorer}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// hookNameRe is the shape of a hook name in the sanitizer header.
var hookNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Row is one table row. Hook (CP 7.13c) is the compiler-rt system-call hook
// of a syscall row (the <call> of __sanitizer_syscall_pre_<call>). Kernel
// (CP 7.15) is the kernel name a handler row is numbered by: the signal
// (SIGUSR1) of a flag or ignore row, rt_sigreturn for the restorer. regop
// rows have neither.
type Row struct {
	OS, CPU, Func, Kind, Target string
	Hook                        string
	Kernel                      string
	Line                        int
}

// NumberName is the kernel name arch/os/syscall_numbers.tbl numbers the row
// by: a syscall row's target, a handler row's kernel name; "" for a row
// with no number (regop).
func (r Row) NumberName() string {
	switch r.Kind {
	case KindSyscall:
		return r.Target
	case KindHandler:
		return r.Kernel
	}
	return ""
}

// Numbered reports whether the row has a line in the numbers file.
func (r Row) Numbered() bool { return r.NumberName() != "" }

// ParseTable reads syscalls.tbl: five fields per row and a sixth, the hook,
// on a syscall row; '#' comments and blank lines skipped, every field
// checked, (os, cpu, function) unique. A syscall row must name a seam
// function (Funcs) and its hook: a thunk no sanitizer can see into is
// refused, never generated (CP 7.13c).
func ParseTable(src []byte) ([]Row, error) {
	var rows []Row
	seen := map[[3]string]int{}
	sc := bufio.NewScanner(bytes.NewReader(src))
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 5 && f[3] == KindSyscall {
			return nil, fmt.Errorf("%s:%d: function %s (%s %s) names no compiler-rt hook: a syscall row needs a sixth field, the <call> of __sanitizer_syscall_pre_<call> (usually the target, here %s), so the sanitizer builds can wrap its thunk (CP 7.13c)",
				TablePath, n, f[2], f[0], f[1], f[4])
		}
		want := 5
		if len(f) > 3 && (f[3] == KindSyscall || f[3] == KindHandler) {
			want = 6
		}
		if len(f) != want {
			return nil, fmt.Errorf("%s:%d: want %d fields (os cpu function kind target, and hook on a syscall row or kernel name on a handler row), got %d", TablePath, n, want, len(f))
		}
		r := Row{OS: f[0], CPU: f[1], Func: f[2], Kind: f[3], Target: f[4], Line: n}
		if want == 6 && r.Kind == KindSyscall {
			r.Hook = f[5]
		} else if want == 6 {
			r.Kernel = f[5]
		}
		if err := r.check(); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", TablePath, n, err)
		}
		key := [3]string{r.OS, r.CPU, r.Func}
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("%s:%d: %s %s %s repeats line %d", TablePath, n, r.OS, r.CPU, r.Func, prev)
		}
		seen[key] = n
		rows = append(rows, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r Row) check() error {
	if !slices.Contains(OSes, r.OS) {
		return fmt.Errorf("unknown os %q (known: %s)", r.OS, strings.Join(OSes, ", "))
	}
	if !slices.Contains(CPUs, r.CPU) {
		return fmt.Errorf("unknown cpu %q (known: %s; a CPU needs a posix lane first)", r.CPU, strings.Join(CPUs, ", "))
	}
	if !identRe.MatchString(r.Func) {
		return fmt.Errorf("function %q is not a C identifier", r.Func)
	}
	if !identRe.MatchString(r.Target) {
		return fmt.Errorf("target %q is not a C identifier", r.Target)
	}
	switch r.Kind {
	case KindSyscall:
		if _, ok := FuncByDecl(r.Func); !ok {
			return fmt.Errorf("syscall row for %q, which has no seam function (osgen.Funcs)", r.Func)
		}
		if !hookNameRe.MatchString(r.Hook) {
			return fmt.Errorf("function %s: hook %q is not a compiler-rt system-call hook name (lower-case letters, digits, underscores)", r.Func, r.Hook)
		}
	case KindRegop:
		return r.checkRegop()
	case KindHandler:
		if !slices.Contains(handlerTargets, r.Target) {
			return fmt.Errorf("handler target %q (known: %s)", r.Target, strings.Join(handlerTargets, ", "))
		}
		return r.checkHandler()
	default:
		return fmt.Errorf("unknown kind %q (known: %s, %s, %s)", r.Kind, KindSyscall, KindRegop, KindHandler)
	}
	return nil
}

// checkHandler ties a handler row to the signal model (CP 7.15): a flag or
// ignore row names a Signal (by stem) of that kind and its kernel name, the
// restorer row the restorer and rt_sigreturn.
func (r Row) checkHandler() error {
	if r.Target == TargetRestorer {
		if r.Func != RestorerStem || r.Kernel != RestorerCall {
			return fmt.Errorf("restorer row %s %s: want function %s and kernel name %s", r.Func, r.Kernel, RestorerStem, RestorerCall)
		}
		return nil
	}
	s, ok := SignalByStem(r.Func)
	if !ok {
		return fmt.Errorf("handler row for %q, which is not a signal of the model (osgen.Signals)", r.Func)
	}
	if s.Flag != (r.Target == TargetFlag) {
		return fmt.Errorf("handler row %s: target %s, but the model says flag=%v", r.Func, r.Target, s.Flag)
	}
	if r.Kernel != s.Kernel {
		return fmt.Errorf("handler row %s: kernel name %s, the model says %s", r.Func, r.Kernel, s.Kernel)
	}
	return nil
}

// HasFile reports whether the row generates an assembly file: every syscall
// and regop row, and the flag and restorer handler rows.
func (r Row) HasFile() bool {
	return r.Kind == KindSyscall || r.Kind == KindRegop || (r.Kind == KindHandler && r.Target != TargetIgnore)
}

// ThunkPath is the generated assembly of a row:
// arch/<os>/t_os_sys_<stem>.<cpu>.S (a handler or regop row's stem is its
// function).
func (r Row) ThunkPath() string {
	if r.Kind == KindHandler || r.Kind == KindRegop {
		return "arch/" + r.OS + "/t_os_sys_" + r.Func + "." + r.CPU + ".S"
	}
	f, _ := FuncByDecl(r.Func)
	return "arch/" + r.OS + "/" + f.Symbol() + "." + r.CPU + ".S"
}
