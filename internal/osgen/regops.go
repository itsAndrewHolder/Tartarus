package osgen

import (
	"bytes"
	"fmt"
	"strings"
)

// Floating-point environment (CP 7.16, Q39b): the regop rows of the table.
// <fenv.h> is C99, so no lane has a strict-C89 libc path; each CPU gets two
// generated functions over its FP control and status register:
//
//	t_os_sys_fp_get  returns the CPU's environment word,
//	t_os_sys_fp_set  writes one back,
//
// and the fp_get file also holds t_os_sys_fp_bits, the CPU's bit table
// (where each rounding mode, exception flag and flush-to-zero sit in the
// word). C only masks and compares through that table, so no per-CPU
// constant appears in C (as for the signal tables of CP 7.15). Both
// functions touch no memory C can see and enter no kernel, so a regop row
// carries no hook and no number.

// Regop stems, in the order each CPU lists them.
const (
	FPGetStem = "fp_get"
	FPSetStem = "fp_set"
)

// RegopStems is the regop rows of every CPU, in table order.
var RegopStems = []string{FPGetStem, FPSetStem}

// regopTargets names the fixed, documented instruction sequence of each
// regop row per CPU: [fp_get, fp_set].
var regopTargets = map[string][]string{
	"x86_64":  {"mxcsr_read", "mxcsr_write"},
	"i386":    {"x87_mxcsr_read", "x87_mxcsr_write"},
	"sparc":   {"fsr_read", "fsr_write"},
	"sparc64": {"fsr_read", "fsr_write"},
}

// FPBits is a CPU's bit table: the field value of each rounding mode in
// t_os_fp_round_t order (nearest, down, up, zero), the field's mask, the
// bit of each exception flag in T_OS_FP_INEXACT..T_OS_FP_INVALID order (inexact, underflow,
// overflow, divzero, invalid), and the flush-to-zero bit (0: none).
type FPBits struct {
	Round     [4]uint32
	RoundMask uint32
	Flags     [5]uint32
	FTZ       uint32
}

// Words is the table as t_os_sys_fp_bits holds it (FPBitsCount words).
func (b FPBits) Words() []uint32 {
	out := append([]uint32{}, b.Round[:]...)
	out = append(out, b.RoundMask)
	out = append(out, b.Flags[:]...)
	return append(out, b.FTZ)
}

// Indexes into t_os_sys_fp_bits (seam header enum).
const (
	fpRoundIdx     = 0
	fpRoundMaskIdx = 4
	fpFlagIdx      = 5
	fpFTZIdx       = 10
	FPBitsCount    = 11
)

// mxcsrBits is the MXCSR layout (Intel SDM vol. 1, the MXCSR register): RC in bits
// 13-14 (00 nearest, 01 down, 10 up, 11 zero), the sticky flags PE 0x20,
// UE 0x10, OE 0x08, ZE 0x04, IE 0x01, FTZ in bit 15. The i386 word uses the
// same layout: its x87 status flags sit in the same bits 0-5 and its x87
// control word's RC field (bits 10-11) has the same encoding.
var mxcsrBits = FPBits{
	Round:     [4]uint32{0x0000, 0x2000, 0x4000, 0x6000},
	RoundMask: 0x6000,
	Flags:     [5]uint32{0x20, 0x10, 0x08, 0x04, 0x01},
	FTZ:       0x8000,
}

// fsrBits is the SPARC FSR layout (SPARC V8 and V9 architecture manuals): RD in
// bits 31-30 (0 nearest, 1 toward zero, 2 toward +inf, 3 toward -inf), the
// accrued exception flags aexc in bits 9-5 (nva 0x200, ofa 0x100,
// ufa 0x80, dza 0x40, nxa 0x20). FSR.NS (bit 22) is implementation-defined
// (an implementation may ignore it), so the table offers no flush-to-zero
// and t_os_fp_ftz_set answers T_OS_UNSUPPORTED on SPARC.
var fsrBits = FPBits{
	Round:     [4]uint32{0x00000000, 0xC0000000, 0x80000000, 0x40000000},
	RoundMask: 0xC0000000,
	Flags:     [5]uint32{0x20, 0x80, 0x100, 0x40, 0x200},
	FTZ:       0,
}

// FPBitsOf is the bit table of each CPU.
var FPBitsOf = map[string]FPBits{
	"x86_64":  mxcsrBits,
	"i386":    mxcsrBits,
	"sparc":   fsrBits,
	"sparc64": fsrBits,
}

// RegopSymbol is the seam function of a regop stem.
func RegopSymbol(stem string) string { return "t_os_sys_" + stem }

// checkRegop ties a regop row to the model: a stem of RegopStems and the
// CPU's target for it.
func (r Row) checkRegop() error {
	t, ok := regopTargets[r.CPU]
	if !ok || len(t) != len(RegopStems) {
		return fmt.Errorf("regop row for cpu %s, which has no FP environment model (one sequence per stem of %s)", r.CPU, strings.Join(RegopStems, ", "))
	}
	for i, s := range RegopStems {
		if r.Func == s {
			if r.Target != t[i] {
				return fmt.Errorf("regop row %s on %s: target %s, the model's sequence is %s", r.Func, r.CPU, r.Target, t[i])
			}
			return nil
		}
	}
	return fmt.Errorf("regop row for %q, which is not a regop of the model (%s)", r.Func, strings.Join(RegopStems, ", "))
}

// checkRegopRows requires every CPU with a row to have, in RegopStems
// order, exactly one regop row per stem.
func checkRegopRows(rows []Row) error {
	byCPU := map[string][]Row{}
	var cpus []string
	for _, r := range rows {
		k := r.OS + " " + r.CPU
		if _, seen := byCPU[k]; !seen {
			cpus = append(cpus, k)
			byCPU[k] = nil
		}
		if r.Kind == KindRegop {
			byCPU[k] = append(byCPU[k], r)
		}
	}
	for _, k := range cpus {
		rs := byCPU[k]
		if len(rs) != len(RegopStems) {
			return fmt.Errorf("%s: %s has %d regop rows; want %s", TablePath, k, len(rs), strings.Join(RegopStems, " then "))
		}
		for i, s := range RegopStems {
			if rs[i].Func != s {
				return fmt.Errorf("%s:%d: %s regop row %d is %s, want %s", TablePath, rs[i].Line, k, i+1, rs[i].Func, s)
			}
		}
	}
	return nil
}

// regopBody is the instructions of one regop.
type regopBody struct {
	insns          []string
	runs, clobbers string
	insn           string // the instructions C has no syntax for (port-kit column)
}

func regopFor(cpu, stem string) (regopBody, error) {
	get := stem == FPGetStem
	switch cpu {
	case "x86_64":
		if get {
			return regopBody{
				insns:    []string{"stmxcsr -4(%rsp)", "movl -4(%rsp), %eax", "ret"},
				runs:     "stores MXCSR into the red zone below %rsp and returns it in %eax",
				clobbers: "%rax (the result)",
				insn:     "`stmxcsr`",
			}, nil
		}
		return regopBody{
			insns:    []string{"movl %edi, -4(%rsp)", "ldmxcsr -4(%rsp)", "ret"},
			runs:     "stores the word (%edi) into the red zone below %rsp and loads MXCSR from it",
			clobbers: "nothing but MXCSR",
			insn:     "`ldmxcsr`",
		}, nil
	case "i386":
		if get {
			return regopBody{
				insns: []string{
					"subl $8, %esp", "stmxcsr (%esp)", "fnstsw 4(%esp)",
					"movzwl 4(%esp), %ecx", "andl $0x3f, %ecx",
					"movl (%esp), %eax", "orl %ecx, %eax", "addl $8, %esp", "ret",
				},
				runs:     "stores MXCSR and the x87 status word on the stack and returns MXCSR with the x87 exception flags (status bits 0-5, the same bits as MXCSR's) ORed in, in %eax, so the flags read are the union of both units; MXCSR needs SSE, which every i386 lane has (doubles in SSE2, -msse2 -mfpmath=sse)",
				clobbers: "%eax (the result), %ecx and the flags",
				insn:     "`stmxcsr`, `fnstsw`",
			}, nil
		}
		return regopBody{
			insns: []string{
				"movl 4(%esp), %eax", "subl $28, %esp", "fnstenv (%esp)",
				"movl %eax, %ecx", "shrl $3, %ecx", "andl $0x0c00, %ecx",
				"movzwl (%esp), %edx", "andl $0xf3ff, %edx", "orl %ecx, %edx", "movw %dx, (%esp)",
				"movl %eax, %ecx", "andl $0x3f, %ecx",
				"movzwl 4(%esp), %edx", "andl $0xffc0, %edx", "orl %ecx, %edx", "movw %dx, 4(%esp)",
				"fldenv (%esp)", "ldmxcsr 32(%esp)", "addl $28, %esp", "ret",
			},
			runs:     "loads MXCSR from the word (the stack argument), and through fnstenv and fldenv of the 28-byte x87 environment sets the x87 control word's RC field (bits 10-11) from the word's RC (bits 13-14) and the x87 status word's exception flags (bits 0-5) from the word's bits 0-5; every other x87 control and status bit is kept (flush-to-zero, MXCSR bit 15, has no x87 counterpart)",
			clobbers: "%eax, %ecx, %edx and the flags",
			insn:     "`fnstenv`, `fldenv`, `ldmxcsr`",
		}, nil
	case "sparc":
		if get {
			return regopBody{
				insns:    []string{"save %sp, -96, %sp", "st %fsr, [%fp - 4]", "ld [%fp - 4], %i0", "ret", "restore"},
				runs:     "opens a register window with a stack frame, stores FSR into it and returns it in %i0 (the caller's %o0)",
				clobbers: "nothing (a new register window)",
				insn:     "`st %fsr`",
			}, nil
		}
		return regopBody{
			insns:    []string{"save %sp, -96, %sp", "st %i0, [%fp - 4]", "ld [%fp - 4], %fsr", "nop", "nop", "nop", "ret", "restore"},
			runs:     "opens a register window with a stack frame, stores the word (%i0) into it and loads FSR from it; three nops cover the delay the SPARC architecture allows before FP instructions see an FSR write, so the caller's next FP operation uses the new mode",
			clobbers: "nothing but FSR (a new register window)",
			insn:     "`ld %fsr`",
		}, nil
	case "sparc64":
		if get {
			return regopBody{
				insns:    []string{"save %sp, -192, %sp", "st %fsr, [%fp + 2043]", "lduw [%fp + 2043], %i0", "ret", "restore"},
				runs:     "opens a register window with a stack frame (stack bias 2047), stores FSR's low 32 bits into it with st (the V9 STFSR, which holds RD, the flags and fcc0) and returns them zero-extended in %i0 (the caller's %o0)",
				clobbers: "nothing (a new register window)",
				insn:     "`st %fsr`",
			}, nil
		}
		return regopBody{
			insns:    []string{"save %sp, -192, %sp", "st %i0, [%fp + 2043]", "ld [%fp + 2043], %fsr", "nop", "nop", "nop", "ret", "restore"},
			runs:     "opens a register window with a stack frame (stack bias 2047), stores the word (%i0) into it and loads FSR's low 32 bits from it with ld (the V9 LDFSR, which keeps fcc1-fcc3); three nops cover the FSR write delay",
			clobbers: "nothing but FSR (a new register window)",
			insn:     "`ld %fsr`",
		}, nil
	}
	return regopBody{}, fmt.Errorf("no regop emitter for cpu %q", cpu)
}

// fpBitsTable renders t_os_sys_fp_bits of a CPU.
func fpBitsTable(cpu string) string {
	d := cpuDataOf[cpu]
	names := []string{"nearest", "down", "up", "zero", "rounding field mask",
		"inexact", "underflow", "overflow", "divzero", "invalid", "flush-to-zero (0: none)"}
	var lines []string
	for i, w := range FPBitsOf[cpu].Words() {
		lines = append(lines, fmt.Sprintf("%s 0x%08x /* %s */", d.word, w, names[i]))
	}
	return dataObject(cpu, ".section .rodata", "t_os_sys_fp_bits", 4, 4*FPBitsCount, lines)
}

// RegopFile is arch/<os>/t_os_sys_<stem>.<cpu>.S of a regop row.
func RegopFile(r Row) ([]byte, string, error) {
	if r.Kind != KindRegop {
		return nil, "", fmt.Errorf("%s:%d: no regop for %s row %s", TablePath, r.Line, r.Kind, r.Func)
	}
	if err := r.checkRegop(); err != nil {
		return nil, "", fmt.Errorf("%s:%d: %w", TablePath, r.Line, err)
	}
	body, err := regopFor(r.CPU, r.Func)
	if err != nil {
		return nil, "", err
	}
	sym := RegopSymbol(r.Func)
	syms := []string{sym}
	what := "the floating-point environment word of " + r.CPU
	reason := "read the FP control and status register (CP 7.16, Q39b replaces <fenv.h>)"
	if r.Func == FPSetStem {
		reason = "write the FP control and status register (CP 7.16, Q39b replaces <fenv.h>)"
	}
	about := []string{
		fmt.Sprintf("%s (%s, declared in core/t_os/t_os_sys.h) %s %s, linked on every posix lane of this CPU (core/t_os tree_sources).", sym, r.Target, map[bool]string{true: "returns", false: "writes"}[r.Func == FPGetStem], what),
		"What runs: " + body.runs + ". No memory but that stack slot is touched, nothing is called and the kernel is not entered.",
		"Clobbers: " + body.clobbers + ".",
	}
	text := textFunc(r.CPU, sym, body.insns)
	if r.Func == FPGetStem {
		syms = append(syms, "t_os_sys_fp_bits")
		about = append(about, "t_os_sys_fp_bits: where each rounding mode (t_os_fp_round_t order), the rounding field, each exception flag (T_OS_FP_INEXACT..T_OS_FP_INVALID order) and flush-to-zero sit in the word (0: the CPU has none), so C needs no per-CPU constant.")
		text += fpBitsTable(r.CPU)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "/* @tartarus-asm arch=%s reason=%s symbols=%s */\n", r.CPU, reason, strings.Join(syms, ","))
	b.WriteString("/* Generated by internal/osgen from arch/os/syscalls.tbl (CP 7.16); do\n * not edit.\n")
	for _, a := range about {
		b.WriteString(wrapComment(a))
	}
	b.WriteString(" * Why not C: C89 has no access to the FP control and status register,\n * and <fenv.h> is C99. */\n")
	b.WriteString(text)
	b.WriteString("\n")
	b.WriteString("    .section .note.GNU-stack,\"\",@progbits\n")
	return b.Bytes(), body.insn, nil
}

// fpSeam is the FP environment part of the seam header.
func fpSeam() string {
	return fmt.Sprintf(`
/*
 * Floating-point environment (CP 7.16, Q39b). Per CPU, the regop rows of
 * the table generate arch/<os>/t_os_sys_fp_get.<cpu>.S (the reader and the
 * bit table below) and arch/<os>/t_os_sys_fp_set.<cpu>.S (the writer). The
 * environment word is the CPU's own (MXCSR on x86_64; MXCSR with the x87
 * flags and rounding control on i386; FSR on SPARC): t_os_posix.c only
 * masks and compares it through t_os_sys_fp_bits.
 */
enum {
    T_OS_SYS_FP_ROUND = %d,
    T_OS_SYS_FP_ROUND_COUNT = 4,
    T_OS_SYS_FP_ROUND_MASK = %d,
    T_OS_SYS_FP_FLAG = %d,
    T_OS_SYS_FP_FLAG_COUNT = 5,
    T_OS_SYS_FP_FTZ = %d,
    T_OS_SYS_FP_BITS_COUNT = %d
};

/* Where each rounding mode (t_os_fp_round_t order, from
 * T_OS_SYS_FP_ROUND), the rounding field (T_OS_SYS_FP_ROUND_MASK), each
 * exception flag (T_OS_FP_INEXACT..T_OS_FP_INVALID bit order, from T_OS_SYS_FP_FLAG) and
 * flush-to-zero (T_OS_SYS_FP_FTZ; 0: none) sit in the word. */
extern const t_u32 t_os_sys_fp_bits[T_OS_SYS_FP_BITS_COUNT];

/* The CPU's floating-point environment word. */
t_u32 %s(void);

/* Write the environment word, flags included; the next FP operation uses
 * it. A caller changes some bits by reading the word, changing them and
 * writing it back with no FP operation in between. */
void %s(t_u32 env);
`, fpRoundIdx, fpRoundMaskIdx, fpFlagIdx, fpFTZIdx, FPBitsCount, RegopSymbol(FPGetStem), RegopSymbol(FPSetStem))
}
