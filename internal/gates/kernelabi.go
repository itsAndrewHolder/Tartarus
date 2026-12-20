package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// runDoctorKernelABI is the doctor gate doc-kernel-abi (CP 8.21). The
// real-kernel init makes its own system calls by the numbers of the lane's
// generated t_kernel_abi.h, so every number must be the image's: for each
// kernel row it compiles gen.KernelABISource with the row's compiler and
// ABI flags to assembly (nothing runs on the guest CPU) and requires every
// measured constant to equal the table in internal/gen/kernelabi.go.
func runDoctorKernelABI(ctx context.Context) (diag.GateResult, []diag.Diagnostic) {
	const gateName = "doc-kernel-abi"
	start := time.Now()
	fail := func(msg string) (diag.GateResult, []diag.Diagnostic) {
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "kernel ABI numbers do not match the image"},
			[]diag.Diagnostic{{
				Gate: gateName, Tool: "tartarus", RuleID: "T-DOCTOR-KERNEL-ABI", Severity: "error",
				File: "internal/gen/kernelabi.go", Message: msg,
				Hint: "Set the table in internal/gen/kernelabi.go to the measured values (the image's headers are the source of truth) and run tartarus gen lanetypes.",
			}}
	}
	tmp, err := os.MkdirTemp("", "tartarus-kabi-")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "abi.c")
	if err := os.WriteFile(src, []byte(gen.KernelABISource()), 0o644); err != nil {
		return fail(err.Error())
	}
	rows := gen.KernelABILanes()
	if len(rows) == 0 {
		return fail("the lane registry has no kernel row")
	}
	var bad []string
	for _, row := range rows {
		out := filepath.Join(tmp, row.Name+".s")
		args := append(append([]string{}, row.Kernel.CFlags...), "-O0", "-S", "-o", out, src)
		if res := runCmd(ctx, CompileTimeout, nil, tmp, row.Toolchain, args...); res.ExitCode != 0 {
			return fail(fmt.Sprintf("%s: %s could not compile the measurement: %s", row.Name, row.Toolchain, strings.TrimSpace(res.Stderr)))
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			return fail(err.Error())
		}
		vals, err := gen.ParseKernelABIAsm(asm, row.Endian == lanes.EndianBig)
		if err != nil {
			return fail(fmt.Sprintf("%s: %v", row.Name, err))
		}
		bad = append(bad, gen.CheckKernelABI(row.Name, vals)...)
	}
	if len(bad) > 0 {
		return fail(strings.Join(bad, "\n"))
	}
	return diag.GateResult{Name: gateName, Status: diag.StatusPass, DurationMs: time.Since(start).Milliseconds(),
		Summary: fmt.Sprintf("%d kernel ABI constants match the image on %d kernel rows", gen.KernelABICount(), len(rows))}, nil
}
