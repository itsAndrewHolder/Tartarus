package gates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// CP 7.13: the doctor's checks of the OS-call thunks.

// thunkOS is the OS of every posix lane's thunks. The registry has no OS
// field: every os_backend=posix lane is Linux today, and macOS and Windows
// use their system libraries, never a thunk.
const thunkOS = "linux"

// osThunksMissing returns, for each function of fns (marked thunk in lane
// l's table), why no generated thunk serves l: no syscalls.tbl row for
// (linux, l.AsmArch) or no generated file under archRoot. Empty when every
// one is served.
func osThunksMissing(archRoot string, l lanes.Lane, fns []string) []string {
	if len(fns) == 0 {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(archRoot, "os", "syscalls.tbl"))
	if err != nil {
		return []string{err.Error()}
	}
	rows, err := osgen.ParseTable(raw)
	if err != nil {
		return []string{err.Error()}
	}
	var missing []string
	for _, fn := range fns {
		var row *osgen.Row
		for i := range rows {
			if rows[i].OS == thunkOS && rows[i].CPU == l.AsmArch && rows[i].Func == fn && rows[i].Kind == osgen.KindSyscall {
				row = &rows[i]
				break
			}
		}
		if row == nil {
			missing = append(missing, fmt.Sprintf("%s: no %s %s row in arch/os/syscalls.tbl", fn, thunkOS, l.AsmArch))
			continue
		}
		// CP 8.21b: the CPU's one generated file holds every entry.
		cpuFile := osgen.CPUFilePath(thunkOS, l.AsmArch)
		p := filepath.Join(archRoot, filepath.FromSlash(contract.TreeSourceArchRel(cpuFile)))
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, fmt.Sprintf("%s: %s not generated", fn, cpuFile))
		}
	}
	return missing
}

// runDoctorOSSyscalls is the doctor gate doc-os-syscalls: it re-derives the
// system-call number of every syscall row of arch/os/syscalls.tbl, and the
// signal or rt_sigreturn number of every handler row (CP 7.15), from the
// image's kernel UAPI headers, checks osgen.SARestorer against each CPU's
// signal header and osgen.SockOptOf against its socket header (CP 7.17),
// and requires the result to equal the
// committed arch/os/syscall_numbers.tbl byte for byte (the pattern of
// doc-os-decls: host go test has no sparc header).
func runDoctorOSSyscalls(_ context.Context) (diag.GateResult, []diag.Diagnostic) {
	const gateName = "doc-os-syscalls"
	start := time.Now()
	fail := func(msg string) (diag.GateResult, []diag.Diagnostic) {
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "syscall numbers do not match the image"},
			[]diag.Diagnostic{{
				Gate: gateName, Tool: "tartarus", RuleID: "T-DOCTOR-OS-SYSCALLS", Severity: "error",
				File: osgen.NumbersPath, Message: msg,
				Hint: "Commit the derived file below (the image's headers are the source of truth) and run go generate ./internal/osgen.",
			}}
	}
	raw, err := os.ReadFile(filepath.Join(archDir(), "os", "syscalls.tbl"))
	if err != nil {
		return fail(err.Error())
	}
	rows, err := osgen.ParseTable(raw)
	if err != nil {
		return fail(err.Error())
	}
	readSig := func(cpu string) ([]byte, error) {
		p, ok := osgen.SignalHeaders[cpu]
		if !ok {
			return nil, fmt.Errorf("no UAPI signal header known for %s", cpu)
		}
		return os.ReadFile(p)
	}
	nums, err := osgen.DeriveNumbers(rows, func(cpu string) ([]byte, error) {
		p, ok := osgen.UAPIHeaders[cpu]
		if !ok {
			return nil, fmt.Errorf("no UAPI header known for %s", cpu)
		}
		return os.ReadFile(p)
	}, readSig)
	if err != nil {
		return fail(err.Error())
	}
	// CP 7.15: the generated sigaction records set SA_SIGINFO (the rt frame
	// the restorer unwinds) and SA_RESTORER where the kernel reads the
	// restorer from the record (osgen.SASigInfo, osgen.SARestorer).
	for _, cpu := range osgen.CPUs {
		raw, err := readSig(cpu)
		if err != nil {
			return fail(err.Error())
		}
		if err := osgen.CheckSARestorer(cpu, raw); err != nil {
			return fail(err.Error())
		}
		generic, err := os.ReadFile(osgen.GenericSignalDefs)
		if err != nil {
			return fail(err.Error())
		}
		if err := osgen.CheckSASigInfo(cpu, raw, generic); err != nil {
			return fail(err.Error())
		}
		// CP 7.17: the per-CPU SOL_SOCKET and SO_ERROR of t_os_sys_sockopt.
		sock, err := os.ReadFile(osgen.SocketHeaders[cpu])
		if err != nil {
			return fail(err.Error())
		}
		if err := osgen.CheckSockOpt(cpu, sock); err != nil {
			return fail(err.Error())
		}
	}
	want := osgen.RenderNumbers(nums)
	got, err := os.ReadFile(filepath.Join(archDir(), "os", "syscall_numbers.tbl"))
	if err != nil {
		return fail(fmt.Sprintf("no committed numbers (%v); derived:\n%s", err, want))
	}
	if !bytes.Equal(got, want) {
		return fail(fmt.Sprintf("committed numbers differ from the image's UAPI headers; derived:\n%s", want))
	}
	return diag.GateResult{Name: gateName, Status: diag.StatusPass, DurationMs: time.Since(start).Milliseconds(),
		Summary: fmt.Sprintf("%d syscall and handler rows: numbers match the image's UAPI headers; SA_SIGINFO, SA_RESTORER, SOL_SOCKET and SO_ERROR match on %d CPUs", len(nums), len(osgen.CPUs))}, nil
}

// sanitizerLinkFlags are the -fsanitize sets of the L4 sanitizer profiles
// (layer4ProfilesFor, and RunLayer4's L4-tsan), by buildProfile.Sanitizer.
var sanitizerLinkFlags = []struct{ sanitizer, flag string }{
	{"asan_ubsan", "-fsanitize=address,undefined"},
	{"msan", "-fsanitize=memory"},
	{"tsan", "-fsanitize=thread"},
	{"tysan", "-fsanitize=type"},
}

// hookLinkProbe is a C program that references both hooks of every h, so
// it links only against a runtime that carries them all.
func hookLinkProbe(hooks []osgen.Hook) []byte {
	var b bytes.Buffer
	b.WriteString("#include <sanitizer/linux_syscall_hooks.h>\nint main(void)\n{\n")
	for _, h := range hooks {
		zeros := make([]string, h.Args)
		for i := range zeros {
			zeros[i] = "0"
		}
		fmt.Fprintf(&b, "    __sanitizer_syscall_pre_%s(%s);\n", h.Name, strings.Join(zeros, ", "))
		fmt.Fprintf(&b, "    __sanitizer_syscall_post_%s(%s);\n", h.Name, strings.Join(append([]string{"0"}, zeros...), ", "))
	}
	b.WriteString("    return 0;\n}\n")
	return b.Bytes()
}

// runDoctorOSHooks is the doctor gate doc-os-hooks (CP 7.13c). It
// re-derives the compiler-rt system-call hook of every syscall row of
// arch/os/syscalls.tbl from the image's sanitizer/linux_syscall_hooks.h and
// requires the result to equal the committed arch/os/syscall_hooks.tbl byte
// for byte (the pattern of doc-os-syscalls: host go test may have no
// clang). Then it links a program that calls every one of those hooks
// under each L4 sanitizer: the link must succeed exactly for the
// sanitizers whose thunks the gates wrap (thunkHookSanitizers), so a
// runtime that gains or loses the hooks is noticed here.
func runDoctorOSHooks(ctx context.Context) (diag.GateResult, []diag.Diagnostic) {
	const gateName = "doc-os-hooks"
	start := time.Now()
	fail := func(msg string) (diag.GateResult, []diag.Diagnostic) {
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "sanitizer system-call hooks do not match the image"},
			[]diag.Diagnostic{{
				Gate: gateName, Tool: "tartarus", RuleID: "T-DOCTOR-OS-HOOKS", Severity: "error",
				File: osgen.HooksPath, Message: msg,
				Hint: "Name hooks the image's sanitizer header defines in arch/os/syscalls.tbl, commit the derived file and run go generate ./internal/osgen; a sanitizer runtime that gained or lost the hooks needs thunkHookSanitizers (internal/gates/thunksan.go) changed with it.",
			}}
	}
	raw, err := os.ReadFile(filepath.Join(archDir(), "os", "syscalls.tbl"))
	if err != nil {
		return fail(err.Error())
	}
	rows, err := osgen.ParseTable(raw)
	if err != nil {
		return fail(err.Error())
	}
	header, err := os.ReadFile(osgen.HooksHeader)
	if err != nil {
		return fail(fmt.Sprintf("no sanitizer header in the image: %v", err))
	}
	hooks, err := osgen.DeriveHooks(rows, header)
	if err != nil {
		return fail(err.Error())
	}
	want := osgen.RenderHooks(hooks)
	got, err := os.ReadFile(filepath.Join(archDir(), "os", "syscall_hooks.tbl"))
	if err != nil {
		return fail(fmt.Sprintf("no committed hooks (%v); derived:\n%s", err, want))
	}
	if !bytes.Equal(got, want) {
		return fail(fmt.Sprintf("committed hooks differ from the image's sanitizer header; derived:\n%s", want))
	}
	work, err := os.MkdirTemp("", "tartarus-doc-hooks-*")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(work)
	probe := filepath.Join(work, "hooks.c")
	if err := os.WriteFile(probe, hookLinkProbe(hooks), 0o644); err != nil {
		return fail(err.Error())
	}
	cc := driverForCompliance("clang", "")
	var with, without []string
	for _, s := range sanitizerLinkFlags {
		res := runCmd(ctx, CompileTimeout, nil, work, cc, s.flag, probe, "-o", filepath.Join(work, "hooks-"+s.sanitizer))
		linked := res.ExitCode == 0
		switch {
		case linked && !thunkHookSanitizers[s.sanitizer]:
			return fail(fmt.Sprintf("the %s runtime (%s) now links every system-call hook, but its gate links the OS-call thunks unwrapped", s.sanitizer, s.flag))
		case !linked && thunkHookSanitizers[s.sanitizer]:
			return fail(fmt.Sprintf("the %s runtime (%s) does not link the system-call hooks its gate wraps the OS-call thunks in:\n%s", s.sanitizer, s.flag, strings.TrimSpace(res.Stderr)))
		case !linked && !strings.Contains(res.Stderr, "__sanitizer_syscall_"):
			return fail(fmt.Sprintf("the %s hook probe (%s) failed for another reason than a missing hook:\n%s", s.sanitizer, s.flag, strings.TrimSpace(res.Stderr)))
		}
		if linked {
			with = append(with, s.sanitizer)
		} else {
			without = append(without, s.sanitizer)
		}
	}
	return diag.GateResult{Name: gateName, Status: diag.StatusPass, DurationMs: time.Since(start).Milliseconds(),
		Summary: fmt.Sprintf("%d hooks match the image's sanitizer header; runtimes with them: %s; without: %s",
			len(hooks), strings.Join(with, ", "), strings.Join(without, ", "))}, nil
}
