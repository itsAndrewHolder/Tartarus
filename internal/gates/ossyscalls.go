package gates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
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
		p := filepath.Join(archRoot, filepath.FromSlash(contract.TreeSourceArchRel(row.ThunkPath())))
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, fmt.Sprintf("%s: %s not generated", fn, row.ThunkPath()))
		}
	}
	return missing
}

// runDoctorOSSyscalls is the doctor gate doc-os-syscalls: it re-derives the
// system-call number of every syscall row of arch/os/syscalls.tbl from the
// image's kernel UAPI headers and requires the result to equal the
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
	nums, err := osgen.DeriveNumbers(rows, func(cpu string) ([]byte, error) {
		p, ok := osgen.UAPIHeaders[cpu]
		if !ok {
			return nil, fmt.Errorf("no UAPI header known for %s", cpu)
		}
		return os.ReadFile(p)
	})
	if err != nil {
		return fail(err.Error())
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
		Summary: fmt.Sprintf("%d syscall rows: numbers match the image's UAPI headers", len(nums))}, nil
}
