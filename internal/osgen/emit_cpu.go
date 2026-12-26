package osgen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmmark"
)

// CP 8.21b: one assembly file per Linux CPU.
//
// arch/linux/t_os_sys.<cpu>.S holds everything of the CPU that C cannot
// express, and nothing else:
//   - one generic system-call entry, t_os_sys_call (the number first, then up
//     to six arguments in the C convention), with a typed label per seam
//     function (t_os_sys_k_<stem>, called by the generated C bindings) and,
//     on the CPUs with a kernel lane, the kernel init's t_kernel_sys_* labels
//     at the same address;
//   - the six signal handler entries (two instructions each: load the flag
//     slot, join one shared body) and the restorer;
//   - the FP control-register read and write;
//   - the runtime's t_rt_write and t_rt_trap;
//   - t_host_env_entry (C89 declares no environ);
//   - on x86_64, the TSC read t_cycles_lo/t_cycles_hi;
//   - the CPU's data: call numbers in seam order, signal numbers, flag
//     slots, rt_sigaction records, FP bit table, socket option pair and, on
//     SPARC, the restorer argument rt_sigaction takes.
// It is the Linux lane runtime (CP 8.21b), linked once into every Linux build and by the L3-kernel
// init.

// pieceSection opens the code section of one piece of a CPU file
// (.text.<name>, allocated and executable). The ELF section of a code
// piece that a program never references is dropped by --gc-sections. A
// new section starts byte-aligned; SPARC instructions need 4.
func pieceSection(cpu, name string) string {
	s := "    .section .text." + name + ",\"ax\",@progbits\n"
	if cpu == "sparc" || cpu == "sparc64" {
		s += "    .align 4\n"
	}
	return s
}

// CPUFilePath is the CPU's one file, repository-relative.
func CPUFilePath(os, cpu string) string { return "arch/" + os + "/t_os_sys." + cpu + ".S" }

// CPUFileRel is the Linux CPU file relative to arch/.
func CPUFileRel(cpu string) string { return "linux/t_os_sys." + cpu + ".S" }

// IsCPUFile reports whether a repository-relative path is one of the
// per-CPU files, and of which CPU.
func IsCPUFile(path string) (string, bool) {
	for _, c := range CPUs {
		for _, o := range OSes {
			if path == CPUFilePath(o, c) {
				return c, true
			}
		}
	}
	return "", false
}

// KernelLabels are the L3-kernel init's typed labels (arch/kernel/
// t_kernel_sys.h, CP 8.21), on the CPUs KernelCPUs lists.
var KernelLabels = []string{
	"t_kernel_sys_chdir", "t_kernel_sys_close", "t_kernel_sys_dup2", "t_kernel_sys_execve",
	"t_kernel_sys_exit", "t_kernel_sys_fork", "t_kernel_sys_getpid", "t_kernel_sys_ioctl",
	"t_kernel_sys_ioctl_int", "t_kernel_sys_open", "t_kernel_sys_reboot", "t_kernel_sys_socket",
	"t_kernel_sys_uname", "t_kernel_sys_wait4", "t_kernel_sys_write",
}

// KernelCPUs are the CPUs of the L3-kernel rows (lanes asm_arch).
var KernelCPUs = map[string]bool{"i386": true, "sparc": true, "sparc64": true}

// genericEntry is t_os_sys_call's body: the C arguments (number, a1..a6)
// into the kernel's registers, the trap, the error convention of the CPU
// (x86: the kernel's -errno; SPARC: the carry flag, then the negated errno).
// A sixth argument past the C registers is read from the caller's outgoing
// argument area, which is mapped even when the caller passed fewer; the
// kernel ignores what a call does not take.
func genericEntry(cpu string) ([]string, string, error) {
	switch cpu {
	case "x86_64":
		return []string{
			"movq %rdi, %rax", "movq %rsi, %rdi", "movq %rdx, %rsi", "movq %rcx, %rdx",
			"movq %r8, %r10", "movq %r9, %r8", "movq 8(%rsp), %r9", "6: syscall", "ret",
		}, "`syscall`", nil
	case "i386":
		// pushal saves every register (the result's slot is 28(%esp));
		// the result goes into that slot so popal restores it as %eax.
		return []string{
			"pushal",
			"movl 36(%esp), %eax", "movl 40(%esp), %ebx", "movl 44(%esp), %ecx", "movl 48(%esp), %edx",
			"movl 52(%esp), %esi", "movl 56(%esp), %edi", "movl 60(%esp), %ebp",
			"6: int $0x80", "movl %eax, 28(%esp)", "popal", "ret",
		}, "`int $0x80`", nil
	case "sparc":
		return []string{
			"mov %o0, %g1", "mov %o1, %o0", "mov %o2, %o1", "mov %o3, %o2", "mov %o4, %o3",
			"mov %o5, %o4", "ld [%sp + 92], %o5", "6: ta 0x10", "bcc 1f", "nop", "sub %g0, %o0, %o0",
			"1: retl", "nop",
		}, "`ta 0x10`, carry-flag error return", nil
	case "sparc64":
		return []string{
			"mov %o0, %g1", "mov %o1, %o0", "mov %o2, %o1", "mov %o3, %o2", "mov %o4, %o3",
			"mov %o5, %o4", "ldx [%sp + 2223], %o5", "6: ta 0x6d", "bcc %xcc, 1f", "nop", "sub %g0, %o0, %o0",
			"1: retl", "nop",
		}, "`ta 0x6d`, `%xcc` carry-flag error return", nil
	}
	return nil, "", fmt.Errorf("no generic system-call entry for cpu %q", cpu)
}

// flagEntries is the six handler entries and their shared body: entry i
// loads its slot's byte offset and joins the body, which loads the slot and,
// when it is not NULL, stores 1 into the flag word with one aligned 32-bit
// store, async-signal-safe by construction as the per-signal bodies were
// (flagBody). The last entry falls into the body.
func flagEntries(cpu string, flags []Signal) ([]string, error) {
	d := cpuDataOf[cpu]
	var out []string
	last := len(flags) - 1
	for i, s := range flags {
		off := i * d.ptrBytes
		switch cpu {
		case "x86_64", "i386":
			load := fmt.Sprintf("movl $%d, %%eax", off)
			if cpu == asmmark.Arch {
				out = append(out, s.Symbol()+": "+asmmark.Insn, load)
			} else {
				out = append(out, s.Symbol()+": "+load)
			}
			if i != last {
				out = append(out, "jmp 3f")
			}
		case "sparc":
			if i != last {
				out = append(out, s.Symbol()+": ba 3f", fmt.Sprintf("mov %d, %%o3", off))
			} else {
				out = append(out, fmt.Sprintf("%s: mov %d, %%o3", s.Symbol(), off))
			}
		case "sparc64":
			if i != last {
				out = append(out, s.Symbol()+": ba,pt %xcc, 3f", fmt.Sprintf("mov %d, %%o3", off))
			} else {
				out = append(out, fmt.Sprintf("%s: mov %d, %%o3", s.Symbol(), off))
			}
		default:
			return nil, fmt.Errorf("no handler entries for cpu %q", cpu)
		}
	}
	switch cpu {
	case "x86_64":
		out = append(out, "3: leaq t_os_sys_sigslot(%rip), %rcx", "movq (%rcx,%rax), %rax",
			"testq %rax, %rax", "je 4f", "movl $1, (%rax)", "4: ret")
	case "i386":
		out = append(out, "3: call 4f", "4: popl %ecx", "addl $_GLOBAL_OFFSET_TABLE_+[.-4b], %ecx",
			"leal t_os_sys_sigslot@GOTOFF(%ecx), %ecx", "movl (%ecx,%eax), %eax",
			"testl %eax, %eax", "je 5f", "movl $1, (%eax)", "5: ret")
	case "sparc":
		out = append(out, "3: sethi %hi(t_os_sys_sigslot), %o1", "or %o1, %lo(t_os_sys_sigslot), %o1",
			"ld [%o1 + %o3], %o1", "cmp %o1, 0", "be 4f", "mov 1, %o2", "st %o2, [%o1]", "4: retl", "nop")
	case "sparc64":
		out = append(out, "3: sethi %pc22(t_os_sys_sigslot-8), %o1", "or %o1, %pc10(t_os_sys_sigslot-4), %o1",
			"rd %pc, %o2", "add %o1, %o2, %o1", "ldx [%o1 + %o3], %o1", "cmp %o1, 0", "be %xcc, 4f",
			"mov 1, %o2", "st %o2, [%o1]", "4: retl", "nop")
	}
	return out, nil
}

// rtBodies is the runtime's t_rt_write (a write(2) whose C arguments are
// already the kernel's order: it loads the call number and falls into the
// shared trap at label 6, so the error convention is the entry's) and
// t_rt_trap (one trapping instruction).
func rtBodies(cpu string) (write, trap []string, err error) {
	switch cpu {
	case "x86_64":
		return []string{"movl $1, %eax"}, []string{"ud2"}, nil
	case "i386":
		return []string{"pushal", "movl $4, %eax", "movl 36(%esp), %ebx", "movl 40(%esp), %ecx",
			"movl 44(%esp), %edx"}, []string{"ud2"}, nil
	case "sparc":
		return []string{"mov 4, %g1"}, []string{"unimp 0"}, nil
	case "sparc64":
		return []string{"mov 4, %g1"}, []string{"illtrap 0"}, nil
	}
	return nil, nil, fmt.Errorf("no runtime bodies for cpu %q", cpu)
}

// splitEntry cuts the generic entry at its trap (label 6): the argument
// moves stay in the entry's section and end with a jump forward to the
// trap, which lives in the runtime's section with t_rt_write (CP 8.21b,
// Andrew 2026-12-16). A program that only asserts links the trap and
// t_rt_write, not the entry; there is still one trap instruction per CPU.
// On SPARC the entry's last argument load fills the branch's delay slot.
func splitEntry(cpu string, gen []string) (moves, trap []string, err error) {
	i := 0
	for i < len(gen) && !strings.HasPrefix(gen[i], "6: ") {
		i++
	}
	if i == 0 || i == len(gen) {
		return nil, nil, fmt.Errorf("generic entry for cpu %q has no argument moves before its trap label 6", cpu)
	}
	moves = append([]string{}, gen[:i-1]...)
	last := gen[i-1]
	switch cpu {
	case "sparc":
		moves = append(moves, "ba 6f", last)
	case "sparc64":
		moves = append(moves, "ba,pt %xcc, 6f", last)
	default:
		moves = append(moves, last, "jmp 6f")
	}
	return moves, gen[i:], nil
}

// envBody is t_host_env_entry: environ[index], or NULL when environ is
// NULL or not linked (the C library's vector, weak here: the L3-kernel init
// links no C library; C89 declares no environ).
func envBody(cpu string) ([]string, error) {
	switch cpu {
	case "x86_64":
		return []string{"movq environ@GOTPCREL(%rip), %rax", "testq %rax, %rax", "je 1f", "movq (%rax), %rax", "testq %rax, %rax",
			"je 1f", "movl %edi, %edi", "movq (%rax,%rdi,8), %rax", "1: ret"}, nil
	case "i386":
		return []string{"call 1f", "1: popl %eax", "addl $_GLOBAL_OFFSET_TABLE_+(.-1b), %eax",
			"movl environ@GOT(%eax), %eax", "testl %eax, %eax", "je 2f", "movl (%eax), %eax", "testl %eax, %eax", "je 2f",
			"movl 4(%esp), %ecx", "movl (%eax,%ecx,4), %eax", "2: ret"}, nil
	case "sparc":
		return []string{"sethi %hi(environ), %o1", "orcc %o1, %lo(environ), %o1", "be 2f", "nop",
			"ld [%o1], %o1", "cmp %o1, 0", "be 2f",
			"sll %o0, 2, %o2", "ld [%o1 + %o2], %o1", "2: retl", "mov %o1, %o0"}, nil
	case "sparc64":
		return []string{"sethi %pc22(_GLOBAL_OFFSET_TABLE_-8), %o1", "or %o1, %pc10(_GLOBAL_OFFSET_TABLE_-4), %o1",
			"rd %pc, %o2", "add %o1, %o2, %o1", "sethi %gdop_hix22(environ), %o2",
			"xor %o2, %gdop_lox10(environ), %o2", "ldx [%o1 + %o2], %o1, %gdop(environ)", "brz,pn %o1, 2f", "nop", "ldx [%o1], %o1",
			"cmp %o1, 0", "be %xcc, 2f", "sll %o0, 3, %o2", "ldx [%o1 + %o2], %o1", "2: retl", "mov %o1, %o0"}, nil
	}
	return nil, fmt.Errorf("no environment read for cpu %q", cpu)
}

// cyclesBodies is the x86_64 TSC read between lfences (CP 6.10c).
var cyclesBodies = map[string][][]string{
	"x86_64": {
		{"lfence", "rdtsc", "lfence", "ret"},
		{"lfence", "rdtsc", "lfence", "movl %edx, %eax", "ret"},
	},
}

// packList renders items n per line after prefix ("    .globl ") with
// ", " between them.
func packList(prefix string, items []string, n int) string {
	var b strings.Builder
	for i := 0; i < len(items); i += n {
		j := min(i+n, len(items))
		b.WriteString(prefix + strings.Join(items[i:j], ", ") + "\n")
	}
	return b.String()
}

// packLabels renders labels n per line ("a: b: c:"): GNU as takes several
// labels on one line, all at the address that follows.
func packLabels(labels []string, n int) string {
	var b strings.Builder
	for i := 0; i < len(labels); i += n {
		j := min(i+n, len(labels))
		b.WriteString(strings.Join(labels[i:j], ": ") + ":\n")
	}
	return b.String()
}

// emitInsns renders instructions, keeping a leading "label:" at column 0.
func emitInsns(b *strings.Builder, insns []string) {
	for _, in := range insns {
		if i := strings.Index(in, ": "); i > 0 && !strings.ContainsAny(in[:i], " \t,%$") {
			b.WriteString(in + "\n")
			continue
		}
		b.WriteString("    " + in + "\n")
	}
}

// CPUFile is arch/linux/t_os_sys.<cpu>.S. nr maps (os, cpu, function) to
// the call number, as numbersFor builds it; sigNr maps each Signal's stem to
// its kernel number on the CPU.
func CPUFile(cpu string, rows []Row, nr map[[3]string]int, sigNr map[string]int) ([]byte, error) {
	d, ok := cpuDataOf[cpu]
	if !ok {
		return nil, fmt.Errorf("no per-CPU file emitter for cpu %q", cpu)
	}
	os := OSes[0]
	have := map[string]Row{}
	var restorer *Row
	for i := range rows {
		r := rows[i]
		if r.OS != os || r.CPU != cpu {
			continue
		}
		if r.Kind == KindSyscall {
			have[r.Func] = r
		}
		if r.Kind == KindHandler && r.Target == TargetRestorer {
			restorer = &rows[i]
		}
	}
	if restorer == nil {
		return nil, fmt.Errorf("%s: cpu %s has no restorer row", TablePath, cpu)
	}
	var nums []string
	for _, f := range Funcs {
		r, ok := have[f.Decl]
		if !ok {
			return nil, fmt.Errorf("%s: cpu %s has no syscall row for %s: every seam function needs a number on every CPU", TablePath, cpu, f.Decl)
		}
		n, ok := nr[[3]string{r.OS, r.CPU, r.Func}]
		if !ok {
			return nil, fmt.Errorf("%s:%d: no call number for %s on %s", TablePath, r.Line, r.Func, cpu)
		}
		nums = append(nums, fmt.Sprint(n))
	}
	gen, genInsn, err := genericEntry(cpu)
	if err != nil {
		return nil, err
	}
	flags := FlagSignals()
	handlers, err := flagEntries(cpu, flags)
	if err != nil {
		return nil, err
	}
	rest, _, err := restorerBody(cpu, nr[[3]string{restorer.OS, restorer.CPU, restorer.Func}])
	if err != nil {
		return nil, err
	}
	fpGet, err := regopFor(cpu, FPGetStem)
	if err != nil {
		return nil, err
	}
	fpSet, err := regopFor(cpu, FPSetStem)
	if err != nil {
		return nil, err
	}
	rtWrite, rtTrap, err := rtBodies(cpu)
	if err != nil {
		return nil, err
	}
	env, err := envBody(cpu)
	if err != nil {
		return nil, err
	}
	var sigNums []string
	for _, s := range Signals {
		n, ok := sigNr[s.Stem]
		if !ok {
			return nil, fmt.Errorf("%s: cpu %s has no handler row for %s", TablePath, cpu, s.Stem)
		}
		sigNums = append(sigNums, fmt.Sprint(n))
	}

	labels := make([]string, 0, len(Funcs)+len(KernelLabels))
	for _, f := range Funcs {
		labels = append(labels, f.LabelSymbol())
	}
	if KernelCPUs[cpu] {
		labels = append(labels, KernelLabels...)
	}
	var handlerSyms []string
	for _, s := range flags {
		handlerSyms = append(handlerSyms, s.Symbol())
	}
	code := append([]string{"t_os_sys_call"}, labels...)
	code = append(code, handlerSyms...)
	code = append(code, RestorerSymbol(), RegopSymbol(FPGetStem), RegopSymbol(FPSetStem),
		"t_rt_write", "t_rt_trap", "t_host_env_entry")
	cycles := cyclesBodies[cpu]
	if cycles != nil {
		code = append(code, "t_cycles_lo", "t_cycles_hi")
	}
	data := []string{"t_os_sys_nr", "t_os_sys_signo", "t_os_sys_fp_bits", SockOptSymbol,
		"t_os_sys_sigslot", "t_os_sys_sigact", "t_os_sys_sa_restorer"}
	syms := append(append([]string{}, code...), data...)

	var b strings.Builder
	fmt.Fprintf(&b, "/* @tartarus-asm arch=%s reason=Linux system-call entry, signal handlers and restorer, FP control register, runtime trap and write, environment read%s symbols=%s */\n",
		cpu, map[bool]string{true: ", TSC read", false: ""}[cycles != nil], strings.Join(syms, ","))
	b.WriteString("/* Generated by internal/osgen from arch/os/syscalls.tbl and\n * arch/os/syscall_numbers.tbl (CP 8.21b); do not edit.\n")
	b.WriteString(wrapComment("The one assembly file of Linux " + cpu + ": the lane runtime (CP 8.21b), linked once into every Linux build of this CPU and by the L3-kernel init. It holds only what C cannot express; the C bindings core/t_os/t_os_sys_<stem>_sys.c widen the arguments and pass the call number."))
	b.WriteString(wrapComment("t_os_sys_call: the generic entry, (number, a1..a6) in the C convention moved into the kernel's registers, then " + genInsn + ". Every t_os_sys_k_<stem> (include/tartarus_os_sys.h)" + map[bool]string{true: " and every t_kernel_sys_* (arch/kernel/t_kernel_sys.h)", false: ""}[KernelCPUs[cpu]] + " is a typed label at its address. A sixth argument comes from the caller's outgoing argument area, mapped even when a call passes fewer; the kernel ignores what a call does not take."))
	b.WriteString(wrapComment("The handler entries t_os_sys_sig_<name> load their flag slot's offset and join one body that stores 1 into the registered flag word with one aligned 32-bit store, or nothing when the slot is NULL: async-signal-safe by construction, and invisible to the sanitizers, which do not know a raw rt_sigaction installed it. " + RestorerSymbol() + " is rt_sigreturn, entered with the kernel's signal frame on the stack. t_os_sys_fp_get and t_os_sys_fp_set read and write the FP control and status register (C89 has no access to it, and <fenv.h> is C99). t_rt_write and t_rt_trap serve the runtime: a write(2), and one trapping instruction that works with a broken stack. t_host_env_entry returns environ[index] (C89 declares no environ)." + map[bool]string{true: " t_cycles_lo and t_cycles_hi read the TSC between lfences (Intel exposes it only as an instruction).", false: ""}[cycles != nil]))
	b.WriteString(wrapComment("Data: t_os_sys_nr, the call numbers in seam order; t_os_sys_signo, the signal numbers in t_os_signal_t order; t_os_sys_fp_bits; t_os_sys_sockopt (SOL_SOCKET, SO_ERROR); t_os_sys_sigslot, the flag words C registers; t_os_sys_sigact, the rt_sigaction records (handler, flags, restorer, mask: one per flag signal, then the default action and ignore); t_os_sys_sa_restorer, the restorer argument SPARC's rt_sigaction takes (its address less 8), 0 elsewhere."))
	b.WriteString(" * Why not C: C89 has no syntax for a system call, a signal frame or a\n * machine register. */\n")

	moves, trap, err := splitEntry(cpu, gen)
	if err != nil {
		return nil, err
	}
	mark := asmmark.Enter(cpu) // CP 9.14: every entry may be called through a pointer
	b.WriteString("    .weak environ\n")
	b.WriteString(packList("    "+d.global+" ", syms, 10))
	// CP 8.21b: every piece has a section of its own, so a link with
	// --gc-sections keeps only what the program calls. The entry's
	// argument moves jump to the one trap, which shares the runtime's
	// section with t_rt_write: a program that only asserts keeps the trap,
	// not the entry.
	b.WriteString(pieceSection(cpu, "t_os_sys_call"))
	b.WriteString(packLabels(append([]string{"t_os_sys_call"}, labels...), 8) + mark)
	emitInsns(&b, moves)
	b.WriteString(pieceSection(cpu, "t_rt"))
	b.WriteString("t_rt_write:\n" + mark)
	emitInsns(&b, rtWrite)
	emitInsns(&b, trap)
	b.WriteString("t_rt_trap:\n" + mark)
	emitInsns(&b, rtTrap)
	b.WriteString(pieceSection(cpu, "t_os_sys_sig"))
	emitInsns(&b, handlers)
	b.WriteString(RestorerSymbol() + ":\n" + mark)
	emitInsns(&b, rest)
	b.WriteString(pieceSection(cpu, "t_os_sys_fp"))
	b.WriteString(RegopSymbol(FPGetStem) + ":\n" + mark)
	emitInsns(&b, fpGet.insns)
	b.WriteString(RegopSymbol(FPSetStem) + ":\n" + mark)
	emitInsns(&b, fpSet.insns)
	b.WriteString(pieceSection(cpu, "t_host_env"))
	b.WriteString("t_host_env_entry:\n" + mark)
	emitInsns(&b, env)
	if cycles != nil {
		b.WriteString(pieceSection(cpu, "t_cycles"))
		b.WriteString("t_cycles_lo:\n" + mark)
		emitInsns(&b, cycles[0])
		b.WriteString("t_cycles_hi:\n" + mark)
		emitInsns(&b, cycles[1])
	}

	// Data. Relocated words (the records' handler and restorer, the SPARC
	// restorer argument) live in .data; constants in .rodata.
	o := SockOptOf[cpu]
	var fp []string
	for _, w := range FPBitsOf[cpu].Words() {
		fp = append(fp, fmt.Sprintf("0x%x", w))
	}
	b.WriteString("    .section .rodata\n    .align 4\n")
	b.WriteString("t_os_sys_nr:\n" + packList("    "+d.word+" ", nums, len(nums)))
	b.WriteString("t_os_sys_signo:\n" + packList("    "+d.word+" ", sigNums, 13))
	b.WriteString("t_os_sys_fp_bits:\n" + packList("    "+d.word+" ", fp, 11))
	fmt.Fprintf(&b, "%s:\n    %s 0x%x, 0x%x\n", SockOptSymbol, d.word, o.SolSocket, o.SoError)
	saFlags := SAFlags(cpu)
	mask := "0"
	if d.ptrBytes == 4 {
		mask = "0, 0"
	}
	fmt.Fprintf(&b, "    .data\n    .align %d\nt_os_sys_sigact:\n", d.ptrBytes)
	for _, s := range flags {
		fmt.Fprintf(&b, "    %s %s, 0x%x, %s, %s\n", d.ptr, s.Symbol(), saFlags, RestorerSymbol(), mask)
	}
	fmt.Fprintf(&b, "    %s 0, 0, 0, %s, 1, 0, 0, %s\n", d.ptr, mask, mask)
	// The flag words C registers: zero-initialised, beside the records.
	fmt.Fprintf(&b, "t_os_sys_sigslot:\n    .skip %d\n", d.ptrBytes*len(flags))
	sa := "0"
	if cpu == "sparc" || cpu == "sparc64" {
		sa = RestorerSymbol() + " - 8"
	}
	fmt.Fprintf(&b, "t_os_sys_sa_restorer:\n    %s %s\n", d.ptr, sa)
	b.WriteString("    .section .note.GNU-stack,\"\",@progbits\n" + asmmark.End(cpu))
	var out bytes.Buffer
	out.WriteString(b.String())
	return out.Bytes(), nil
}
