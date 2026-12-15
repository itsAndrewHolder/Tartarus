package osgen

import (
	"bytes"
	"fmt"
	"strings"
)

// Signal flags (CP 7.15, Q39b): the handler rows of the table. Each CPU gets
// one file per flag signal, the handler body t_os_sys_sig_<name> (load the
// signal's slot; when it is not NULL, store 1 through it; return), and the
// restorer's file t_os_sys_sigreturn.<cpu>.S, which holds the restorer (the
// rt_sigreturn call the kernel returns into after a handler) and the CPU's
// three signal tables: the kernel numbers (t_os_sys_signo, Signals order),
// the flag slots (t_os_sys_sigslot, one per flag signal, written by C) and
// the prebuilt rt_sigaction records (t_os_sys_sigact: one per flag signal,
// then the default action, then ignore). C never builds a kernel record, so
// no per-CPU constant (signal numbers, SA_RESTORER) and no integer to
// function pointer conversion (SIG_IGN is 1) appears in C.

// Record indexes after the flag signals' (seam header enum).
const (
	sigactDefault = "T_OS_SYS_SIGACT_DFL"
	sigactIgnore  = "T_OS_SYS_SIGACT_IGN"
)

// cpuData is how a CPU's assembler spells the table directives.
type cpuData struct {
	ptr      string // directive of one pointer-sized word
	ptrBytes int
	word     string // directive of one 32-bit word
	typeObj  string
	typeFn   string
	global   string
}

var cpuDataOf = map[string]cpuData{
	"x86_64":  {".quad", 8, ".long", "@object", "@function", ".globl"},
	"i386":    {".long", 4, ".long", "@object", "@function", ".globl"},
	"sparc":   {".word", 4, ".word", "#object", "#function", ".global"},
	"sparc64": {".xword", 8, ".word", "#object", "#function", ".global"},
}

// sigactBytes is the size of one record: handler, flags, restorer (one
// pointer-sized word each) and the 8-byte mask.
func sigactBytes(cpu string) int { return 3*cpuDataOf[cpu].ptrBytes + 8 }

// flagBody is the instructions of the handler body of flag slot i: the only
// memory it writes is the registered flag word, with one aligned 32-bit
// store (single-copy atomic on every CPU here), so it is async-signal-safe
// by construction. It saves nothing: the kernel restores every register
// from the signal frame when the restorer returns.
func flagBody(cpu string, i int) (insns []string, runs, clobbers string, err error) {
	d := cpuDataOf[cpu]
	off := i * d.ptrBytes
	slot := fmt.Sprintf("t_os_sys_sigslot+%d", off)
	switch cpu {
	case "x86_64":
		insns = []string{
			fmt.Sprintf("movq %s(%%rip), %%rax", slot),
			"testq %rax, %rax", "je 1f", "movl $1, (%rax)", "1:", "ret",
		}
		runs = fmt.Sprintf("loads slot %d of t_os_sys_sigslot (rip-relative) and, when it is not NULL, stores 1 into the flag word it points to with one movl", i)
		clobbers = "%rax and the flags"
	case "i386":
		insns = []string{
			"call 1f", "1:", "popl %ecx",
			"addl $_GLOBAL_OFFSET_TABLE_+[.-1b], %ecx",
			fmt.Sprintf("movl t_os_sys_sigslot@GOTOFF+%d(%%ecx), %%eax", off),
			"testl %eax, %eax", "je 2f", "movl $1, (%eax)", "2:", "ret",
		}
		runs = fmt.Sprintf("finds the GOT through call and pop (position-independent), loads slot %d of t_os_sys_sigslot and, when it is not NULL, stores 1 into the flag word it points to with one movl", i)
		clobbers = "%eax, %ecx and the flags"
	case "sparc":
		insns = []string{
			fmt.Sprintf("sethi %%hi(%s), %%o1", slot),
			fmt.Sprintf("ld [%%o1 + %%lo(%s)], %%o1", slot),
			"cmp %o1, 0", "be 1f", "mov 1, %o2", "st %o2, [%o1]", "1:", "retl", "nop",
		}
		runs = fmt.Sprintf("loads slot %d of t_os_sys_sigslot (absolute address; the SPARC lanes build -fno-pie) and, when it is not NULL, stores 1 into the flag word it points to with one st (mov in the branch delay slot); retl returns to the restorer", i)
		clobbers = "%o1, %o2 and the condition codes"
	case "sparc64":
		insns = []string{
			fmt.Sprintf("sethi %%pc22(%s-8), %%o1", slot),
			fmt.Sprintf("or %%o1, %%pc10(%s-4), %%o1", slot),
			"rd %pc, %o2", "add %o1, %o2, %o1",
			"ldx [%o1], %o1",
			"cmp %o1, 0", "be %xcc, 1f", "mov 1, %o2", "st %o2, [%o1]", "1:", "retl", "nop",
		}
		runs = fmt.Sprintf("forms the address of slot %d of t_os_sys_sigslot position-independently (pc-relative sethi and or, then rd %%pc: the sparc64 lanes may build PIE), loads it and, when it is not NULL, stores 1 into the flag word it points to with one st (mov in the branch delay slot); retl returns to the restorer", i)
		clobbers = "%o1, %o2 and the condition codes"
	default:
		err = fmt.Errorf("no handler body emitter for cpu %q", cpu)
	}
	return insns, runs, clobbers, err
}

// restorerBody is the restorer of a CPU: the rt_sigreturn call, then a trap
// should it ever return.
func restorerBody(cpu string, nr int) ([]string, string, error) {
	switch cpu {
	case "x86_64":
		return []string{fmt.Sprintf("movl $%d, %%eax", nr), "syscall", "ud2"},
			fmt.Sprintf("Linux x86_64 system call %d (rt_sigreturn); the kernel enters it through the handler's ret (SA_RESTORER) with the signal frame on the stack", nr), nil
	case "i386":
		return []string{fmt.Sprintf("movl $%d, %%eax", nr), "int $0x80", "ud2"},
			fmt.Sprintf("Linux i386 system call %d (rt_sigreturn) through int $0x80; the kernel enters it through the handler's ret (SA_RESTORER) with the signal frame on the stack", nr), nil
	case "sparc":
		if nr > 4095 {
			return nil, "", fmt.Errorf("sparc restorer: call number %d does not fit mov's 13-bit immediate", nr)
		}
		return []string{fmt.Sprintf("mov %d, %%g1", nr), "ta 0x10", "unimp 0"},
			fmt.Sprintf("Linux SPARC32 system call %d (rt_sigreturn) through ta 0x10; the kernel enters it through the handler's retl (rt_sigaction's restorer argument is its address less 8)", nr), nil
	case "sparc64":
		if nr > 4095 {
			return nil, "", fmt.Errorf("sparc64 restorer: call number %d does not fit mov's 13-bit immediate", nr)
		}
		return []string{fmt.Sprintf("mov %d, %%g1", nr), "ta 0x6d", "illtrap 0"},
			fmt.Sprintf("Linux SPARC64 system call %d (rt_sigreturn) through ta 0x6d; the kernel enters it through the handler's retl (rt_sigaction's restorer argument is its address less 8)", nr), nil
	}
	return nil, "", fmt.Errorf("no restorer emitter for cpu %q", cpu)
}

// asmFile renders one generated assembly file: the annotation, the comment,
// then body (already indented, with its own section directives).
func asmFile(cpu, reason string, symbols []string, about []string, body string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "/* @tartarus-asm arch=%s reason=%s symbols=%s */\n", cpu, reason, strings.Join(symbols, ","))
	b.WriteString("/* Generated by internal/osgen from arch/os/syscalls.tbl and\n * arch/os/syscall_numbers.tbl (CP 7.15); do not edit.\n")
	for _, a := range about {
		b.WriteString(wrapComment(a))
	}
	b.WriteString(" * Why not C: the kernel calls a signal handler and its restorer with its\n * own frame, and C89 has no syntax for a system call. */\n")
	b.WriteString(body)
	b.WriteString("\n")
	b.WriteString("    .section .note.GNU-stack,\"\",@progbits\n")
	return b.Bytes()
}

// textFunc renders a global function in .text.
func textFunc(cpu, sym string, insns []string) string {
	d := cpuDataOf[cpu]
	var b strings.Builder
	b.WriteString("    .text\n")
	if cpu == "sparc" || cpu == "sparc64" {
		b.WriteString("    .align 4\n")
	}
	fmt.Fprintf(&b, "    %s %s\n    .type %s, %s\n%s:\n", d.global, sym, sym, d.typeFn, sym)
	for _, in := range insns {
		if strings.HasSuffix(in, ":") {
			b.WriteString(in + "\n")
			continue
		}
		b.WriteString("    " + in + "\n")
	}
	fmt.Fprintf(&b, "    .size %s, .-%s\n", sym, sym)
	return b.String()
}

// dataObject renders a global object in section with the given lines.
func dataObject(cpu, section, sym string, align, size int, lines []string) string {
	d := cpuDataOf[cpu]
	var b strings.Builder
	fmt.Fprintf(&b, "    %s\n    .align %d\n    %s %s\n    .type %s, %s\n%s:\n", section, align, d.global, sym, sym, d.typeObj, sym)
	for _, l := range lines {
		b.WriteString("    " + l + "\n")
	}
	fmt.Fprintf(&b, "    .size %s, %d\n", sym, size)
	return b.String()
}

// HandlerBody is arch/<os>/t_os_sys_sig_<name>.<cpu>.S for a flag row.
func HandlerBody(r Row) ([]byte, string, error) {
	sig, ok := SignalByStem(r.Func)
	if !ok || !sig.Flag || r.Kind != KindHandler || r.Target != TargetFlag {
		return nil, "", fmt.Errorf("%s:%d: no handler body for %s row %s", TablePath, r.Line, r.Kind, r.Func)
	}
	slot := -1
	for i, s := range FlagSignals() {
		if s.Stem == sig.Stem {
			slot = i
		}
	}
	insns, runs, clob, err := flagBody(r.CPU, slot)
	if err != nil {
		return nil, "", err
	}
	sym := sig.Symbol()
	about := []string{
		fmt.Sprintf("%s, declared in core/t_os/t_os_sys.h, is the handler of %s on %s (record %d of t_os_sys_sigact), linked on every posix lane of this CPU (core/t_os tree_sources).", sym, sig.Kernel, r.CPU, slot),
		"What runs: " + runs + ". No other memory is touched and nothing is called.",
		"Clobbers: " + clob + ".",
	}
	src := asmFile(r.CPU, "the "+sig.Kernel+" handler body that only sets the flag C registered (CP 7.15, Q39b)", []string{sym}, about, textFunc(r.CPU, sym, insns))
	return src, "none: a handler body the kernel calls (one load, one store)", nil
}

// SignalTables is arch/<os>/t_os_sys_sigreturn.<cpu>.S: the restorer and
// the CPU's signal tables. sigNr holds the kernel number of every Signal of
// the CPU (by stem) and nr the rt_sigreturn number.
func SignalTables(r Row, nr int, sigNr map[string]int) ([]byte, string, error) {
	if r.Kind != KindHandler || r.Target != TargetRestorer {
		return nil, "", fmt.Errorf("%s:%d: no restorer for %s row %s", TablePath, r.Line, r.Kind, r.Func)
	}
	d, ok := cpuDataOf[r.CPU]
	if !ok {
		return nil, "", fmt.Errorf("no signal table emitter for cpu %q", r.CPU)
	}
	insns, runs, err := restorerBody(r.CPU, nr)
	if err != nil {
		return nil, "", err
	}
	var nums []string
	for _, s := range Signals {
		n, ok := sigNr[s.Stem]
		if !ok {
			return nil, "", fmt.Errorf("%s:%d: cpu %s has no handler row for %s", TablePath, r.Line, r.CPU, s.Stem)
		}
		nums = append(nums, fmt.Sprintf("%s %d /* %s */", d.word, n, s.Kernel))
	}
	flags := FlagSignals()
	saFlags := SAFlags(r.CPU)
	mask := ".quad 0"
	switch d.ptr {
	case ".long":
		mask = ".long 0, 0"
	case ".word":
		mask = ".word 0, 0"
	case ".xword":
		mask = ".xword 0"
	}
	var acts []string
	for i, s := range flags {
		acts = append(acts,
			fmt.Sprintf("/* %d: %s */", i, s.Kernel),
			fmt.Sprintf("%s %s", d.ptr, s.Symbol()),
			fmt.Sprintf("%s 0x%x", d.ptr, saFlags),
			fmt.Sprintf("%s %s", d.ptr, RestorerSymbol()),
			mask)
	}
	acts = append(acts,
		fmt.Sprintf("/* %d (%s): the default action */", len(flags), sigactDefault),
		d.ptr+" 0", d.ptr+" 0", d.ptr+" 0", mask,
		fmt.Sprintf("/* %d (%s): ignore (the kernel's handler value 1) */", len(flags)+1, sigactIgnore),
		d.ptr+" 1", d.ptr+" 0", d.ptr+" 0", mask)
	var body strings.Builder
	body.WriteString(textFunc(r.CPU, RestorerSymbol(), insns))
	body.WriteString(dataObject(r.CPU, ".section .rodata", "t_os_sys_signo", 4, 4*len(Signals), nums))
	body.WriteString(dataObject(r.CPU, ".bss", "t_os_sys_sigslot", d.ptrBytes, d.ptrBytes*len(flags),
		[]string{fmt.Sprintf(".skip %d", d.ptrBytes*len(flags))}))
	body.WriteString(dataObject(r.CPU, ".data", "t_os_sys_sigact", d.ptrBytes, sigactBytes(r.CPU)*(len(flags)+2), acts))
	restorerNote := fmt.Sprintf("Each flag record's flags are 0x%x: SA_SIGINFO (0x%x), so the kernel builds the rt frame rt_sigreturn unwinds, and SA_RESTORER (0x%x), so it returns through the record's restorer.",
		saFlags, SASigInfo[r.CPU], SARestorer[r.CPU])
	if SARestorer[r.CPU] == 0 {
		restorerNote = fmt.Sprintf("Each flag record's flags are SA_SIGINFO (0x%x), so the kernel builds the rt frame rt_sigreturn unwinds. The kernel ignores the records' restorer field and takes the restorer as rt_sigaction's fourth argument (the thunk passes it).",
			SASigInfo[r.CPU])
	}
	about := []string{
		RestorerSymbol() + " and the signal tables of " + r.CPU + ", declared in core/t_os/t_os_sys.h and linked on every posix lane of this CPU (core/t_os tree_sources).",
		"What runs: " + runs + "; a trap follows should it ever return. Nothing in C calls it.",
		fmt.Sprintf("Tables: t_os_sys_signo, the kernel numbers of %s in t_os_signal_t order (from the image's UAPI signal header); t_os_sys_sigslot, %d flag words C registers (NULL: not watched); t_os_sys_sigact, %d rt_sigaction records of %d bytes (handler, flags, restorer, mask): one per flag signal, the default action and ignore. The data is pointer-sized relocated words, so it lives in .data.", joinList(signalKernelNames()), len(flags), len(flags)+2, sigactBytes(r.CPU)),
		restorerNote,
	}
	syms := []string{RestorerSymbol(), "t_os_sys_signo", "t_os_sys_sigslot", "t_os_sys_sigact"}
	src := asmFile(r.CPU, "the signal restorer and the tables of the signal flag adapter (CP 7.15, Q39b)", syms, about, body.String())
	return src, restorerInsn(r.CPU), nil
}

func restorerInsn(cpu string) string {
	switch cpu {
	case "x86_64":
		return "`syscall` (rt_sigreturn)"
	case "i386":
		return "`int $0x80` (rt_sigreturn)"
	case "sparc":
		return "`ta 0x10` (Linux system call rt_sigreturn)"
	}
	return "`ta 0x6d` (Linux system call rt_sigreturn)"
}

func signalKernelNames() []string {
	out := make([]string, len(Signals))
	for i, s := range Signals {
		out[i] = s.Kernel
	}
	return out
}

// checkHandlerRows requires every CPU with a syscall row to have, in
// Signals order, one handler row per signal and then the restorer row.
func checkHandlerRows(rows []Row) error {
	byCPU := map[string][]Row{}
	var cpus []string
	for _, r := range rows {
		if _, seen := byCPU[r.OS+" "+r.CPU]; !seen {
			cpus = append(cpus, r.OS+" "+r.CPU)
			byCPU[r.OS+" "+r.CPU] = nil
		}
		if r.Kind == KindHandler {
			byCPU[r.OS+" "+r.CPU] = append(byCPU[r.OS+" "+r.CPU], r)
		}
	}
	for _, k := range cpus {
		hs := byCPU[k]
		if len(hs) != len(Signals)+1 {
			return fmt.Errorf("%s: %s has %d handler rows; want one per signal of osgen.Signals (%d) and the restorer", TablePath, k, len(hs), len(Signals))
		}
		for i, s := range Signals {
			if hs[i].Func != s.Stem {
				return fmt.Errorf("%s:%d: %s handler row %d is %s, want %s (osgen.Signals order)", TablePath, hs[i].Line, k, i+1, hs[i].Func, s.Stem)
			}
		}
		if hs[len(Signals)].Target != TargetRestorer {
			return fmt.Errorf("%s:%d: %s: the restorer row must follow the signal rows", TablePath, hs[len(Signals)].Line, k)
		}
	}
	return nil
}

// signalSeam is the signal part of the seam header.
func signalSeam() string {
	flags := FlagSignals()
	var b strings.Builder
	fmt.Fprintf(&b, `
/*
 * Signal flags (CP 7.15, Q39b). Per CPU, the handler rows of the table
 * generate arch/<os>/t_os_sys_sigreturn.<cpu>.S (the restorer and the
 * tables below) and one handler body per flag signal; t_os_posix.c only
 * registers flag words and passes the prebuilt records to rt_sigaction, so
 * no kernel constant appears in C. Signals are indexed in t_os_signal_t
 * order (core/t_os/t_os.h):
 * %s.
 */
enum {
    T_OS_SYS_SIG_COUNT = %d,
    T_OS_SYS_SIG_FLAGS = %d,
    %s = %d,
    %s = %d,
    T_OS_SYS_SIGACT_COUNT = %d,
    T_OS_SYS_SIGSET_SIZE = 8
};

/* The kernel's rt_sigaction record, in the same order on every Linux CPU
 * here: handler, flags (unsigned long in the kernel), restorer, and the
 * 64-bit signal mask (T_OS_SYS_SIGSET_SIZE bytes). */
typedef struct t_os_sys_sigact_s {
    void (*const handler)(void);
    t_isys flags;
    void (*const restorer)(void);
    t_u32 mask[2];
} t_os_sys_sigact_t;

/* The CPU's kernel signal numbers, in t_os_signal_t order. */
extern const t_i32 t_os_sys_signo[T_OS_SYS_SIG_COUNT];

/* Slot i holds the flag word the handler body of flag signal i stores 1
 * into, or NULL (not watched). */
extern volatile t_u32 *volatile t_os_sys_sigslot[T_OS_SYS_SIG_FLAGS];

/* Records 0 .. T_OS_SYS_SIG_FLAGS - 1 install the handler bodies, then
 * the default action and ignore. */
extern const t_os_sys_sigact_t t_os_sys_sigact[T_OS_SYS_SIGACT_COUNT];
`, joinList(signalKernelNames()), len(Signals), len(flags), sigactDefault, len(flags), sigactIgnore, len(flags)+1, len(flags)+2)
	for i, s := range flags {
		fmt.Fprintf(&b, "\n/* The handler body of %s: stores 1 into *t_os_sys_sigslot[%d] when that\n * slot is not NULL, and nothing else. The kernel calls it; tests may. */\nvoid %s(void);\n", s.Kernel, i, s.Symbol())
	}
	fmt.Fprintf(&b, "\n/* The restorer: the rt_sigreturn call the kernel returns into after a\n * handler body. Never call it. */\nvoid %s(void);\n", RestorerSymbol())
	return b.String()
}
