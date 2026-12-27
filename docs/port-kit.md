# Port kit: the runtime's assembly (CP 6.10c)

Tartarus runtimes use assembly only for instructions C89 has no syntax for
and no toolchain reaches from C: a system call, a privileged register
write, a trap table or trap return, a time-stamp read, and startup before
a stack exists. Everything else is C: memory-mapped devices are `extern
volatile` objects that the linker places (LEON3 APBUART and GPTIMER through
`arch/leon3/leon3.ld`; the DOS BIOS tick word through a generated device
object, below; `docs/misra/mechanisms.md` mech-mmio-windows), and values
such as a zero high word are plain C.

Since CP 8.21c the DOS lanes have no assembly. Their I/O port accesses
and DOS calls are C in the declared port-kit files below, through Open
Watcom's `inp`/`outp` intrinsics (compiled with `-oi`: one `in` or `out`
instruction each, no library call; a flag rather than `#pragma intrinsic`,
which the Tier 0 preprocessor allow-list forbids) and its `intdos`,
`intdosx` and `segread` routines. Each C row lists exactly the toolchain routines its
file calls, and no other runtime C file calls one (Watcom `outp`, `inp`,
`exit`, `_dos_setvect`, `int86`, `intdos`, ...).

`TestPortKit/only_irreducible_assembly` requires the assembly files under
`arch/` and their exported symbols to equal these tables (the runtime's
below, the generated per-CPU files after it);
`TestPortKit/port_kit_c` requires each C row's file to define exactly its
symbols and call exactly its routines; and
`TestPortKit/no_hidden_toolchain_io` requires every other runtime C file to
call none of those library routines.

On Linux the runtime's `t_rt_write` and `t_rt_trap`, and on x86_64 the
cycle counter `t_cycles_lo`/`t_cycles_hi` (`rdtsc` between `lfence`s), live in
the CPU's one generated file `arch/linux/t_os_sys.<cpu>.S` (CP 8.21b; table
under "Generated system call adapters").

Two link rules for that file. Each piece other than the entry and the
runtime's two entries (the signal handlers, the FP register access, the
environment read, the TSC read) has its own `.text.<piece>` section: link
with `-Wl,--gc-sections` and a program carries only what it calls (the
measured and kernel-lane gates and `tartarus-core` do). The 32-bit SPARC
file addresses its flag table and `environ` absolutely: assemble it on its
own with `-fno-pie`, never as an input of a position-independent C-driver
link, where the assembler would turn those addresses into GOT offsets.

| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/leon3/crt0.S` | `_start`, `_trap_table`, `t_leon3_halt`, `t_leon3_enable_traps` | trap table, `%psr`/`%wim`/`%tbr` writes, window overflow and underflow handlers, `rett`, `ta 0`, stack set-up before C |

The DOS port kit in C (CP 8.21c, was `arch/dos/t_rt_asm.asm` and
`arch/dos/cycles.asm`):

| File | Symbols | Toolchain routines it calls |
| :- | :- | :- |
| `arch/dos/t_rt_port.c` | `t_rt_write`, `t_rt_trap`, `t_port_in8`, `t_port_out8`, `t_dos_exit`, `t_dos_set_vector` | `inp`, `outp` (COM1, QEMU exit port), `intdos` (INT 21h exit), `intdosx`, `segread` (INT 21h set vector) |
| `arch/dos/cycles.c` | `t_cycles_lo`, `t_cycles_hi` | `inp`, `outp` (PIT channel 0 latch and count) |
| `arch/dos/t_dos_irq.c` | `t_dos_irq_disable`, `t_dos_irq_enable` | `_disable`, `_enable` (single-core interrupt masking for DOS atomic word, CP 9.5 A1; assumes IF == 1 on entry, not ISR-reentrant; linked on demand) |

`t_cycles_lo` reads the BIOS tick word, then latches and reads the PIT,
then reads the tick word again, and retries if IRQ0 changed it in between:
interrupts stay on (no `cli`), and the value is the one the assembly
returned (tick word high, inverted PIT count low). The tick word is the
device object `t_bios_tick` (`arch/dos/t_dos_devices.h`). Open Watcom's
linker has no script language, so `internal/devmap` writes, from
`arch/devices.json`, a per-lane linker object that only declares the
symbol at its address (an absolute OMF public: 0040:006C on `dos16`, linear
0x46C on `dos32`); the gates link it, and modular exports ship it as
`arch/dos/t_devices_<lane>.obj` beside `cycles.c`. The 16-bit lane compiles
`cycles.c` with `-zt0`, so the compiler reaches that object through its own
segment rather than DGROUP. A new fixed-address device on a Watcom lane is
a row in `arch/devices.json` and a declaration in the lane's device header.

LEON3 traps (v0.4.1 grill-me B8): `crt0.S` leaves PSR.ET clear;
`t_leon3_enable_traps`, a leaf with no `save`, sets it, and C calls it
right after zeroing `.bss`, so no trap handler runs before static storage
is set up (a trap before then puts the CPU in error mode). The fatal-trap
path in `crt0.S` resets the windows and switches to the trap stack with
traps still off; `t_leon3_report_trap` turns them on before it reports.
`TestPortKit/trap_order` pins the order on LEON3 and DOS, and the C call
depth with traps off on LEON3 (at most the six windows crt0 leaves before
an overflow).

## Generated OS-call thunks (CP 7.13)

`core/t_os` makes every OS call through the seam `core/t_os/t_os_sys.h`
(`t_os_sys_<fn>`). Where a lane's headers declare the function under strict
C89 (`arch/<lane>/os_decls.json`, the doctor probe `doc-os-decls`, says
`libc`), the generated C wrapper `core/t_os/t_os_sys_<fn>_libc.c` calls the
C library. Where they do not (`thunk`), the lane builds the generated
binding `core/t_os/t_os_sys_<fn>_sys.c` instead, selected per function by
`core/t_os`'s `source_when` (the one selection model of CP 7.13a); it calls
the typed entry of the CPU's one file `arch/linux/t_os_sys.<cpu>.S`, which
is lane runtime (CP 8.21b), declared in `include/tartarus_os_sys.h` and
linked into every Linux build. A shipped lane selects a thunk only for a function no header
declares under strict C89 (`clock_gettime`, `nanosleep` and `futex` since
CP 7.14; `rt_sigaction` and `pipe2` since CP 7.15, `gettid` and `tgkill` since
CP 9.16; checked by
`TestNoThunkForQualifiedFunctions`); `check --lane-profile` builds all of
them in every gate. `internal/osgen` writes the
thunks, their `@tartarus-asm` headers and this table from
`arch/os/syscalls.tbl` (keyed by OS, CPU and function; `os cpu function kind
target hook`) and `arch/os/syscall_numbers.tbl` (the numbers, derived from the image's kernel
UAPI headers and re-checked by the doctor probe `doc-os-syscalls`);
`TestRegenerationIsClean` fails when any of them is edited by hand. Only the
x86_64 numbers are also checked on the host (`TestRegenerationIsClean`, where
the host has the x86_64 UAPI header); the i386, sparc and sparc64 numbers rest
on the doctor probe alone, since a host has no sparc headers. On x86_64 and
sparc64 a thunk widens only the arguments the kernel reads as a full register
(`size_t` counts zero-extended, the `lseek` offset sign-extended); the kernel's own
system-call entry truncates `int` and `mode_t` arguments to their declared
width. The posix-only test `core/t_os/test_t_os_trace.c` calls every seam
function, `t_os_sys_exit` last, and checks each result, so every gate runs
each thunk a profile selects; `TestThunkTraceEqualsLibcTrace` compares the
thunk and libc builds byte for byte on the host (x86_64 and i386). A thunk
returns `-errno` and the C library `-1`; the seam promises only "below 0",
so the trace compares refusals by sign, not by error number. macOS and
Windows use their system libraries and never this path.

**Signal handler rows (CP 7.15).** A `handler` row (`os cpu function
handler target kernel-name`) is not a system call: `flag` rows emit one
signal's handler body `t_os_sys_sig_<name>`, which loads the flag word
pointer from its slot in `t_os_sys_sigslot` and, when it is not NULL, stores
1 into that word, and nothing else; the `restorer` row emits
`t_os_sys_sigreturn` (one `rt_sigreturn` system call) in a file that also
holds the CPU's tables: `t_os_sys_signo` (kernel signal numbers, read from
the UAPI signal header like the syscall numbers), `t_os_sys_sigslot` (six
flag pointers, the static registration table) and `t_os_sys_sigact` (one
prebuilt `rt_sigaction` record per body, then the default and ignore
records). An `ignore` row (`SIGPIPE`) names a signal that can only be
ignored or defaulted and emits no file. Each flag record sets `SA_SIGINFO`,
so the kernel builds the rt frame `rt_sigreturn` unwinds (the i386 and
32-bit SPARC kernels build an older frame without it), and on x86
`SA_RESTORER` with the restorer in the record; SPARC kernels ignore the
record's restorer and take it as `rt_sigaction`'s fourth argument, which
the generated SPARC thunk passes as the restorer's address less 8 (the
kernel returns to it with `retl`). The doctor probe `doc-os-syscalls`
checks both flag values per CPU against the image's headers. The i386
bodies find the slot table position-independently (`call`/`pop` and
`@GOTOFF`); the SPARC lanes build without PIE and use `sethi`/`or`. No
handler row has a sanitizer hook: the bodies are not system calls and C
never calls the restorer. `internal/slicetest/testdata/os_signal_oracle.c`
(`TestOsSignals`) checks the thunks, tables and bodies against libc on
x86_64 and i386; the slice's tests raise every watched signal on every
posix lane, the real-kernel rows included.

**Sanitizers and thunks (CP 7.13c).** A thunk enters the kernel from
assembly, which no sanitizer instruments: without help MemorySanitizer
reports a buffer the kernel filled as uninitialised, and AddressSanitizer
misses a buffer overflow the kernel makes. compiler-rt ships the help in
`sanitizer/linux_syscall_hooks.h`: `__sanitizer_syscall_pre_<call>` before a
raw system call and `__sanitizer_syscall_post_<call>` after it. So:

- Every `syscall` row of `arch/os/syscalls.tbl` names its hook in a sixth
  field (usually the call's own name; `_exit` uses `exit_group`). A row
  without one is refused, and so is a hook that is not in
  `arch/os/syscall_hooks.tbl`, the hooks derived from the image's header with
  their argument counts (the doctor probe `doc-os-hooks` re-derives the file
  in the image and compares it byte for byte). The seam function's
  arguments must be the call's own, in order: the generator refuses a hook
  whose argument count differs.
- `internal/osgen` also writes the harness-side wrappers, all in
  `arch/linux/san/t_os_sys_k_san.c`, one per call: the pre hook, the thunk under
  the name `t_os_sys_k_<fn>_raw`, the post hook with the result (`exit`: the pre
  hook only). They are harness code, not Tier 0: no slice lists them, no lock
  pins them and no export carries them.
- In `L4-asan-ubsan`, `L4-msan` and `L4-tsan`, a build that links a thunk
  assembles it as every gate does, renames its symbol with
  `objcopy --redefine-sym t_os_sys_k_<fn>=t_os_sys_k_<fn>_raw` and links the
  wrapper, compiled with the same sanitizer flags (without the slice's
  language flags: the compiler's header is not C89). The gate's summary
  names the wrapped thunks. The thunk itself still runs under each
  sanitizer; nothing is exempted and no C library call takes its place.
- `L4-tysan` links the thunks unwrapped and says so: the TypeSanitizer
  runtime of LLVM 20 has no system-call hooks, and it needs none (memory
  the kernel wrote has no recorded type, which it accepts). `doc-os-hooks`
  links a probe under each sanitizer, so a runtime that gains or loses the
  hooks fails the doctor. Every other gate links the thunk unchanged.
- A new OS function therefore needs a hook in the image's header, or its
  thunk is not generated. Only x86_64 thunks get a wrapper: the sanitizer
  gates run on the x86_64 clang lane.

`check --lane-profile testdata/lane_all_thunk` (every function a thunk)
runs `core/t_os` this way; `TestThunkSanitizerE2E` checks the gates'
reports and the negative fixture `testdata/negative/103_thunk_read_overflow`.

### Process environment

The POSIX startup routine saves the environment vector in `environ`.
Strict C89 headers do not declare it. The host adapter reads a single
entry at a time through the target ABI. The caller starts at zero and
stops at the first null pointer. UART has no environment.

`t_host_env_entry` sits in the CPU's generated file `arch/linux/t_os_sys.<cpu>.S`
(CP 8.21b; `environ` is weak there, so the libc-free kernel init links it,
and a NULL `environ` or an unlinked one reads as no entry): a RIP-relative
GOT load on x86_64, a PC-relative GOT load on i386, split high and low
relocations on SPARC32 and a PC-relative GOT load with `rd %pc` on sparc64.
t_host links it through its dependency on t_os, whose lock pins it.

### Kernel-lane init system calls (CP 8.21)

The real-kernel lanes' process 1 (`arch/kernel/t_kernel_init.c`) links no C
library: it starts every test program, including `t_os`'s, so it cannot use
`t_os`. Each CPU has one generic entry that takes the system-call number as
its first argument; the typed prototypes in `arch/kernel/t_kernel_sys.h` are
labels at that one address. The numbers and constants come from
`include/lanes/<lane>/t_kernel_abi.h`, generated and checked against the
lane's compiler by the doctor probe `doc-kernel-abi`. Since CP 8.21b the
labels sit at the generic entry `t_os_sys_call` of the CPU's generated file
`arch/linux/t_os_sys.<cpu>.S` (table below), one entry for the kernel init
and for `t_os`.

### Generated system call adapters

<!-- osgen:begin: generated by internal/osgen from arch/os/syscalls.tbl; do not edit -->
| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/linux/t_os_sys.x86_64.S` | `t_os_sys_call`, `t_os_sys_k_open`, `t_os_sys_k_read`, `t_os_sys_k_write`, `t_os_sys_k_close`, `t_os_sys_k_lseek`, `t_os_sys_k_unlink`, `t_os_sys_k_getpid`, `t_os_sys_k_exit`, `t_os_sys_k_clock_gettime`, `t_os_sys_k_nanosleep`, `t_os_sys_k_futex`, `t_os_sys_k_rt_sigaction`, `t_os_sys_k_gettid`, `t_os_sys_k_tgkill`, `t_os_sys_k_pipe2`, `t_os_sys_k_socket`, `t_os_sys_k_bind`, `t_os_sys_k_listen`, `t_os_sys_k_accept4`, `t_os_sys_k_connect`, `t_os_sys_k_sendto`, `t_os_sys_k_recvfrom`, `t_os_sys_k_shutdown`, `t_os_sys_k_getsockopt`, `t_os_sys_k_fcntl`, `t_os_sys_k_poll`, `t_os_sys_k_sched_getaffinity`, `t_os_sys_k_sched_setaffinity`, `t_os_sys_sig_int`, `t_os_sys_sig_term`, `t_os_sys_sig_hup`, `t_os_sys_sig_usr1`, `t_os_sys_sig_usr2`, `t_os_sys_sig_alrm`, `t_os_sys_sigreturn`, `t_os_sys_fp_get`, `t_os_sys_fp_set`, `t_rt_write`, `t_rt_trap`, `t_host_env_entry`, `t_cycles_lo`, `t_cycles_hi`, `t_os_sys_nr`, `t_os_sys_signo`, `t_os_sys_fp_bits`, `t_os_sys_sockopt`, `t_os_sys_sigslot`, `t_os_sys_sigact`, `t_os_sys_sa_restorer` | `syscall`; none: a handler body the kernel calls (one load, one store); `syscall` (rt_sigreturn); `stmxcsr`; `ldmxcsr` |
| `arch/linux/t_os_sys.i386.S` | `t_os_sys_call`, `t_os_sys_k_open`, `t_os_sys_k_read`, `t_os_sys_k_write`, `t_os_sys_k_close`, `t_os_sys_k_lseek`, `t_os_sys_k_unlink`, `t_os_sys_k_getpid`, `t_os_sys_k_exit`, `t_os_sys_k_clock_gettime`, `t_os_sys_k_nanosleep`, `t_os_sys_k_futex`, `t_os_sys_k_rt_sigaction`, `t_os_sys_k_gettid`, `t_os_sys_k_tgkill`, `t_os_sys_k_pipe2`, `t_os_sys_k_socket`, `t_os_sys_k_bind`, `t_os_sys_k_listen`, `t_os_sys_k_accept4`, `t_os_sys_k_connect`, `t_os_sys_k_sendto`, `t_os_sys_k_recvfrom`, `t_os_sys_k_shutdown`, `t_os_sys_k_getsockopt`, `t_os_sys_k_fcntl`, `t_os_sys_k_poll`, `t_os_sys_k_sched_getaffinity`, `t_os_sys_k_sched_setaffinity`, `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write`, `t_os_sys_sig_int`, `t_os_sys_sig_term`, `t_os_sys_sig_hup`, `t_os_sys_sig_usr1`, `t_os_sys_sig_usr2`, `t_os_sys_sig_alrm`, `t_os_sys_sigreturn`, `t_os_sys_fp_get`, `t_os_sys_fp_set`, `t_rt_write`, `t_rt_trap`, `t_host_env_entry`, `t_os_sys_nr`, `t_os_sys_signo`, `t_os_sys_fp_bits`, `t_os_sys_sockopt`, `t_os_sys_sigslot`, `t_os_sys_sigact`, `t_os_sys_sa_restorer` | `int $0x80`; none: a handler body the kernel calls (one load, one store); `int $0x80` (rt_sigreturn); `stmxcsr`, `fnstsw`; `fnstenv`, `fldenv`, `ldmxcsr` |
| `arch/linux/t_os_sys.sparc.S` | `t_os_sys_call`, `t_os_sys_k_open`, `t_os_sys_k_read`, `t_os_sys_k_write`, `t_os_sys_k_close`, `t_os_sys_k_lseek`, `t_os_sys_k_unlink`, `t_os_sys_k_getpid`, `t_os_sys_k_exit`, `t_os_sys_k_clock_gettime`, `t_os_sys_k_nanosleep`, `t_os_sys_k_futex`, `t_os_sys_k_rt_sigaction`, `t_os_sys_k_gettid`, `t_os_sys_k_tgkill`, `t_os_sys_k_pipe2`, `t_os_sys_k_socket`, `t_os_sys_k_bind`, `t_os_sys_k_listen`, `t_os_sys_k_accept4`, `t_os_sys_k_connect`, `t_os_sys_k_sendto`, `t_os_sys_k_recvfrom`, `t_os_sys_k_shutdown`, `t_os_sys_k_getsockopt`, `t_os_sys_k_fcntl`, `t_os_sys_k_poll`, `t_os_sys_k_sched_getaffinity`, `t_os_sys_k_sched_setaffinity`, `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write`, `t_os_sys_sig_int`, `t_os_sys_sig_term`, `t_os_sys_sig_hup`, `t_os_sys_sig_usr1`, `t_os_sys_sig_usr2`, `t_os_sys_sig_alrm`, `t_os_sys_sigreturn`, `t_os_sys_fp_get`, `t_os_sys_fp_set`, `t_rt_write`, `t_rt_trap`, `t_host_env_entry`, `t_os_sys_nr`, `t_os_sys_signo`, `t_os_sys_fp_bits`, `t_os_sys_sockopt`, `t_os_sys_sigslot`, `t_os_sys_sigact`, `t_os_sys_sa_restorer` | `ta 0x10`; none: a handler body the kernel calls (one load, one store); `ta 0x10` (Linux system call rt_sigreturn); `st %fsr`; `ld %fsr` |
| `arch/linux/t_os_sys.sparc64.S` | `t_os_sys_call`, `t_os_sys_k_open`, `t_os_sys_k_read`, `t_os_sys_k_write`, `t_os_sys_k_close`, `t_os_sys_k_lseek`, `t_os_sys_k_unlink`, `t_os_sys_k_getpid`, `t_os_sys_k_exit`, `t_os_sys_k_clock_gettime`, `t_os_sys_k_nanosleep`, `t_os_sys_k_futex`, `t_os_sys_k_rt_sigaction`, `t_os_sys_k_gettid`, `t_os_sys_k_tgkill`, `t_os_sys_k_pipe2`, `t_os_sys_k_socket`, `t_os_sys_k_bind`, `t_os_sys_k_listen`, `t_os_sys_k_accept4`, `t_os_sys_k_connect`, `t_os_sys_k_sendto`, `t_os_sys_k_recvfrom`, `t_os_sys_k_shutdown`, `t_os_sys_k_getsockopt`, `t_os_sys_k_fcntl`, `t_os_sys_k_poll`, `t_os_sys_k_sched_getaffinity`, `t_os_sys_k_sched_setaffinity`, `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write`, `t_os_sys_sig_int`, `t_os_sys_sig_term`, `t_os_sys_sig_hup`, `t_os_sys_sig_usr1`, `t_os_sys_sig_usr2`, `t_os_sys_sig_alrm`, `t_os_sys_sigreturn`, `t_os_sys_fp_get`, `t_os_sys_fp_set`, `t_rt_write`, `t_rt_trap`, `t_host_env_entry`, `t_os_sys_nr`, `t_os_sys_signo`, `t_os_sys_fp_bits`, `t_os_sys_sockopt`, `t_os_sys_sigslot`, `t_os_sys_sigact`, `t_os_sys_sa_restorer` | `ta 0x6d`; none: a handler body the kernel calls (one load, one store); `ta 0x6d` (Linux system call rt_sigreturn); `st %fsr`; `ld %fsr` |
<!-- osgen:end -->

## Real-kernel lanes (CP 7.13d)

QEMU's user mode (`sparc-user`) runs a guest program on the host kernel and
re-implements the guest's Linux system calls, signal frames and futex
itself. A CPU family that ships Tartarus's own system-call code (the thunks
above, `tplibc-hosted` later) is therefore also run on a real Linux kernel
of that family: gate `L3-kernel`, one row of the lane registry per kernel
ABI per CPU family, never one per OS function.

| Row | Kernel | Machine | Programs |
| :- | :- | :- | :- |
| `sparc-kernel` | sparc64 (`linux-sparc64`) | `qemu-system-sparc64 -M sun4u` | 32-bit SPARC V8, through the kernel's 32-bit system-call path (`ta 0x10`) |
| `i386-kernel` | i386 (`linux-i386`) | `qemu-system-i386 -M pc` | native i386 (`int $0x80`) |
| `sparc64-kernel` | sparc64 (`linux-sparc64`, the same image) | `qemu-system-sparc64 -M sun4u` | native 64-bit SPARC V9 (LP64, big-endian), through the kernel's own system-call path (`ta 0x6d`) |

`sparc64-kernel` (CP 7.13e) is a second kernel ABI of the kernel
`sparc-kernel` boots, not a second kernel: the registry row names the same
image, release and machine and differs in its compiler flags (`-m64`), its
assembly token (`sparc64`) and its trace arch. Its user-mode sibling is the
lane `sparc64-user` (gate `L3-sparc64-user`: 64-bit SPARC glibc under
`qemu-sparc64`), the first lane that is both LP64 and big-endian; it runs
every hosted slice, as `sparc-user` does on 32-bit SPARC.

x86_64 has no row: its programs already run on the host's real kernel. The
kernels come from one pinned kernel.org long-term release, built in the
image's `kernel-builder` stage by `docker/build-kernels.sh` from the full
configs in `arch/kernel/` (`docs/foreign-deps.json`, `linux-kernel`); only
the two images reach `/opt/tartarus/kernels/`. No downloaded binary kernel
is ever run, the emulation is software only (no KVM) and the guest has no
network.

Per slice and row the gate links every selected test program statically
with the row's compiler, writes a newc initramfs itself
(`internal/gates/cpio.go`: `/init`, `/dev/console`, `/dev/null`, `/tmp`,
`/t/<program>`, and `/dev/t_out` on a row whose output port is not its
console) and boots once. `arch/kernel/t_kernel_init.c` is the guest
init: harness code in strict C89 that calls only what the guest's headers
declare, runs each program as a child (a test program is never process 1,
which ignores default-action signals) and reports on the row's output
port (`docs/runtime-markers.md`, `T_KERNEL_*`): a second serial port,
apart from kernel messages, where the kernel registers one (`i386-kernel`);
else the console of a kernel booted silent with `quiet loglevel=0`
(`sparc-kernel` and `sparc64-kernel`: on QEMU's sun4u the kernel registers one serial port). A slice runs here when its build for the row links a source,
test or tree source whose `source_when` names `os_backend: posix`; `check
--lane-profile` applies, so the all-thunk profile runs the thunks on every
row. The rows' traces join `L4-diff-exec`.

A new row is data: a lane with a kernel record in `internal/lanes`
(image, machine arguments, console, output port, ABI flags, trace arch,
boot budget), its `arch/<lane>/os_decls.json` from `doc-os-decls`, a full
kernel config in `arch/kernel/`, one `build` line in
`docker/build-kernels.sh`, and for a new CPU its `syscalls.tbl` rows and
its emitter cases in `internal/osgen` (the generated `t_os_sys.<cpu>.S`). `doc-kernel-<row>` then boots it with a smoke
program. It is admitted only when the family ships our own system-call code
and no other lane already runs that ABI on a real kernel.

The C side of each lane: `arch/leon3/leon3_runtime.c` (`t_rt_write`,
`t_rt_trap`, `.bss` zeroing, trap enabling, the fatal-trap report, and the
copy, fill, compare and length routines a compiler calls; `leon3.ld` binds
`memcpy`, `memset`, `memcmp` and `strlen` to them, because C source may not
declare a name the library owns, MISRA C:2025 Rule 5.10, CP 8.27),
`arch/leon3/cycles.c` (`t_cycles_lo`, `t_cycles_hi`, timer start),
`arch/dos/t_rt_port.c` and `arch/dos/cycles.c` (the port kit above). The DOS
runtime still runs on Open Watcom's startup code and DOS itself
(`env=hosted`); a freestanding 16-bit lane is the bare-lane work in
`docs/research/bare-16bit-lane.md`. `__interrupt` (the interrupt service
routine entry and `iret`) is the one recorded Watcom extension, in
`arch/dos/t_dos_fault16.c` only.
