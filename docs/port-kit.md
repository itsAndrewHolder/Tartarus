# Port kit: the runtime's assembly (CP 6.10c)

Tartarus runtimes use assembly only for instructions C89 has no syntax for:
a system call, an I/O port access, a software interrupt, a privileged
register write, a trap table or trap return, a time-stamp read, and
startup before a stack exists. Everything else is C: memory-mapped
devices are `extern volatile` register-block objects that a linker script
places (LEON3 APBUART and GPTIMER, `docs/misra/mechanisms.md`
mech-mmio-windows), and values such as a zero high word are plain C.
No runtime C file calls a toolchain library routine that hides
assembly (Watcom `outp`, `inp`, `exit`, `_dos_setvect`): those
instructions sit in the declared files below, where `T-L1-ASM-*`
checks them.

`TestPortKit/only_irreducible_assembly` requires the assembly files under
`arch/` and their exported symbols to equal these tables (the runtime's
below, the generated OS-call thunks after it), and
`TestPortKit/no_hidden_toolchain_io` requires runtime C to call none of
those library routines.

| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/linux/t_rt_asm.x86_64.S` | `t_rt_write`, `t_rt_trap` | `syscall` (write), `ud2` |
| `arch/linux/t_rt_asm.sparc.S` | `t_rt_write`, `t_rt_trap` | `ta 0x10` (Linux system call), `unimp` |
| `arch/linux/t_rt_asm.sparc64.S` | `t_rt_write`, `t_rt_trap` | `ta 0x6d` (Linux 64-bit system call), `illtrap` |
| `arch/linux/t_rt_asm.i386.S` | `t_rt_write`, `t_rt_trap` | `int $0x80` (write), `ud2` |
| `arch/native/cycles.x86_64.S` | `t_cycles_lo`, `t_cycles_hi` | `rdtsc`, `lfence` |
| `arch/dos/t_rt_asm.asm` | `t_rt_write`, `t_rt_trap`, `t_port_in8`, `t_port_out8`, `t_dos_exit`, `t_dos_set_vector` | `in`, `out` (COM1, QEMU exit port), `int 21h` (exit, set vector) |
| `arch/dos/cycles.asm` | `t_cycles_lo` | `cli`, `out 43h`, `in 40h` (PIT latch) with flags saved |
| `arch/leon3/crt0.S` | `_start`, `_trap_table`, `_leon3_halt` | trap table, `%psr`/`%wim`/`%tbr` writes, window overflow and underflow handlers, `rett`, `ta 0`, stack set-up before C |

## Generated OS-call thunks (CP 7.13)

`core/t_os` makes every OS call through the seam `core/t_os/t_os_sys.h`
(`t_os_sys_<fn>`). Where a lane's headers declare the function under strict
C89 (`arch/<lane>/os_decls.json`, the doctor probe `doc-os-decls`, says
`libc`), the generated C wrapper `core/t_os/t_os_sys_<fn>_libc.c` calls the
C library. Where they do not (`thunk`), the lane links the generated thunk
below instead: one system call, no other logic, selected per function by
`core/t_os`'s `tree_sources` and `source_when` (the one selection model of
CP 7.13a). A shipped lane selects a thunk only for a function no header
declares under strict C89 (`clock_gettime`, `nanosleep` and `futex` since
CP 7.14; `rt_sigaction`, `kill` and `pipe2` since CP 7.15; checked by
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
never calls the restorer. `internal/gates/testdata/os_signal_oracle.c`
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
- `internal/osgen` also writes, per function, the harness-side wrapper
  `arch/linux/san/t_os_sys_<fn>_san.c`: the pre hook, the thunk under the
  name `t_os_sys_<fn>_raw`, the post hook with the result (`_exit`: the pre
  hook only). It is harness code, not Tier 0: no slice lists it, no lock
  pins it and no export carries it.
- In `L4-asan-ubsan`, `L4-msan` and `L4-tsan`, a build that links a thunk
  assembles it as every gate does, renames its symbol with
  `objcopy --redefine-sym t_os_sys_<fn>=t_os_sys_<fn>_raw` and links the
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

| File | Symbols | Startup vector access |
| :- | :- | :- |
| `arch/linux/t_os_env.x86_64.S` | `t_host_env_entry` | RIP-relative GOT load |
| `arch/linux/t_os_env.i386.S` | `t_host_env_entry` | PC-relative GOT load |
| `arch/linux/t_os_env.sparc.S` | `t_host_env_entry` | Split high and low relocations |
| `arch/linux/t_os_env.sparc64.S` | `t_host_env_entry` | PC-relative GOT load with `rd %pc` |

### Kernel-lane init system calls (CP 8.21)

The real-kernel lanes' process 1 (`arch/kernel/t_kernel_init.c`) links no C
library: it starts every test program, including `t_os`'s, so it cannot use
`t_os`. Each CPU has one generic entry that takes the system-call number as
its first argument; the typed prototypes in `arch/kernel/t_kernel_sys.h` are
labels at that one address. The numbers and constants come from
`include/lanes/<lane>/t_kernel_abi.h`, generated and checked against the
lane's compiler by the doctor probe `doc-kernel-abi`. CP 8.21b merges these
stubs with the Linux thunks into one file per CPU.

| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/kernel/t_kernel_sys.i386.S` | `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write` | `int $0x80` |
| `arch/kernel/t_kernel_sys.sparc.S` | `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write` | `ta 0x10`, carry-flag error return |
| `arch/kernel/t_kernel_sys.sparc64.S` | `t_kernel_sys_chdir`, `t_kernel_sys_close`, `t_kernel_sys_dup2`, `t_kernel_sys_execve`, `t_kernel_sys_exit`, `t_kernel_sys_fork`, `t_kernel_sys_getpid`, `t_kernel_sys_ioctl`, `t_kernel_sys_ioctl_int`, `t_kernel_sys_open`, `t_kernel_sys_reboot`, `t_kernel_sys_socket`, `t_kernel_sys_uname`, `t_kernel_sys_wait4`, `t_kernel_sys_write` | `ta 0x6d`, `%xcc` carry-flag error return |

### Generated system call adapters

<!-- osgen:begin: generated by internal/osgen from arch/os/syscalls.tbl; do not edit -->
| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/linux/t_os_sys_open.x86_64.S` | `t_os_sys_open` | `syscall` (open) |
| `arch/linux/t_os_sys_read.x86_64.S` | `t_os_sys_read` | `syscall` (read) |
| `arch/linux/t_os_sys_write.x86_64.S` | `t_os_sys_write` | `syscall` (write) |
| `arch/linux/t_os_sys_close.x86_64.S` | `t_os_sys_close` | `syscall` (close) |
| `arch/linux/t_os_sys_lseek.x86_64.S` | `t_os_sys_lseek` | `syscall` (lseek) |
| `arch/linux/t_os_sys_unlink.x86_64.S` | `t_os_sys_unlink` | `syscall` (unlink) |
| `arch/linux/t_os_sys_getpid.x86_64.S` | `t_os_sys_getpid` | `syscall` (getpid) |
| `arch/linux/t_os_sys_exit.x86_64.S` | `t_os_sys_exit` | `syscall` (_exit) |
| `arch/linux/t_os_sys_clock_gettime.x86_64.S` | `t_os_sys_clock_gettime` | `syscall` (clock_gettime) |
| `arch/linux/t_os_sys_nanosleep.x86_64.S` | `t_os_sys_nanosleep` | `syscall` (nanosleep) |
| `arch/linux/t_os_sys_futex.x86_64.S` | `t_os_sys_futex` | `syscall` (futex) |
| `arch/linux/t_os_sys_rt_sigaction.x86_64.S` | `t_os_sys_rt_sigaction` | `syscall` (rt_sigaction) |
| `arch/linux/t_os_sys_kill.x86_64.S` | `t_os_sys_kill` | `syscall` (kill) |
| `arch/linux/t_os_sys_pipe2.x86_64.S` | `t_os_sys_pipe2` | `syscall` (pipe2) |
| `arch/linux/t_os_sys_socket.x86_64.S` | `t_os_sys_socket` | `syscall` (socket) |
| `arch/linux/t_os_sys_bind.x86_64.S` | `t_os_sys_bind` | `syscall` (bind) |
| `arch/linux/t_os_sys_listen.x86_64.S` | `t_os_sys_listen` | `syscall` (listen) |
| `arch/linux/t_os_sys_accept4.x86_64.S` | `t_os_sys_accept4` | `syscall` (accept4) |
| `arch/linux/t_os_sys_connect.x86_64.S` | `t_os_sys_connect` | `syscall` (connect) |
| `arch/linux/t_os_sys_sendto.x86_64.S` | `t_os_sys_sendto` | `syscall` (sendto) |
| `arch/linux/t_os_sys_recvfrom.x86_64.S` | `t_os_sys_recvfrom` | `syscall` (recvfrom) |
| `arch/linux/t_os_sys_shutdown.x86_64.S` | `t_os_sys_shutdown` | `syscall` (shutdown) |
| `arch/linux/t_os_sys_getsockopt.x86_64.S` | `t_os_sys_getsockopt`, `t_os_sys_sockopt` | `syscall` (getsockopt) |
| `arch/linux/t_os_sys_fcntl.x86_64.S` | `t_os_sys_fcntl` | `syscall` (fcntl) |
| `arch/linux/t_os_sys_poll.x86_64.S` | `t_os_sys_poll` | `syscall` (poll) |
| `arch/linux/t_os_sys_sig_int.x86_64.S` | `t_os_sys_sig_int` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_term.x86_64.S` | `t_os_sys_sig_term` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_hup.x86_64.S` | `t_os_sys_sig_hup` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr1.x86_64.S` | `t_os_sys_sig_usr1` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr2.x86_64.S` | `t_os_sys_sig_usr2` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_alrm.x86_64.S` | `t_os_sys_sig_alrm` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sigreturn.x86_64.S` | `t_os_sys_sigreturn`, `t_os_sys_signo`, `t_os_sys_sigslot`, `t_os_sys_sigact` | `syscall` (rt_sigreturn) |
| `arch/linux/t_os_sys_fp_get.x86_64.S` | `t_os_sys_fp_get`, `t_os_sys_fp_bits` | `stmxcsr` |
| `arch/linux/t_os_sys_fp_set.x86_64.S` | `t_os_sys_fp_set` | `ldmxcsr` |
| `arch/linux/t_os_sys_open.i386.S` | `t_os_sys_open` | `int $0x80` (open) |
| `arch/linux/t_os_sys_read.i386.S` | `t_os_sys_read` | `int $0x80` (read) |
| `arch/linux/t_os_sys_write.i386.S` | `t_os_sys_write` | `int $0x80` (write) |
| `arch/linux/t_os_sys_close.i386.S` | `t_os_sys_close` | `int $0x80` (close) |
| `arch/linux/t_os_sys_lseek.i386.S` | `t_os_sys_lseek` | `int $0x80` (lseek) |
| `arch/linux/t_os_sys_unlink.i386.S` | `t_os_sys_unlink` | `int $0x80` (unlink) |
| `arch/linux/t_os_sys_getpid.i386.S` | `t_os_sys_getpid` | `int $0x80` (getpid) |
| `arch/linux/t_os_sys_exit.i386.S` | `t_os_sys_exit` | `int $0x80` (_exit) |
| `arch/linux/t_os_sys_clock_gettime.i386.S` | `t_os_sys_clock_gettime` | `int $0x80` (clock_gettime) |
| `arch/linux/t_os_sys_nanosleep.i386.S` | `t_os_sys_nanosleep` | `int $0x80` (nanosleep) |
| `arch/linux/t_os_sys_futex.i386.S` | `t_os_sys_futex` | `int $0x80` (futex) |
| `arch/linux/t_os_sys_rt_sigaction.i386.S` | `t_os_sys_rt_sigaction` | `int $0x80` (rt_sigaction) |
| `arch/linux/t_os_sys_kill.i386.S` | `t_os_sys_kill` | `int $0x80` (kill) |
| `arch/linux/t_os_sys_pipe2.i386.S` | `t_os_sys_pipe2` | `int $0x80` (pipe2) |
| `arch/linux/t_os_sys_socket.i386.S` | `t_os_sys_socket` | `int $0x80` (socket) |
| `arch/linux/t_os_sys_bind.i386.S` | `t_os_sys_bind` | `int $0x80` (bind) |
| `arch/linux/t_os_sys_listen.i386.S` | `t_os_sys_listen` | `int $0x80` (listen) |
| `arch/linux/t_os_sys_accept4.i386.S` | `t_os_sys_accept4` | `int $0x80` (accept4) |
| `arch/linux/t_os_sys_connect.i386.S` | `t_os_sys_connect` | `int $0x80` (connect) |
| `arch/linux/t_os_sys_sendto.i386.S` | `t_os_sys_sendto` | `int $0x80` (sendto) |
| `arch/linux/t_os_sys_recvfrom.i386.S` | `t_os_sys_recvfrom` | `int $0x80` (recvfrom) |
| `arch/linux/t_os_sys_shutdown.i386.S` | `t_os_sys_shutdown` | `int $0x80` (shutdown) |
| `arch/linux/t_os_sys_getsockopt.i386.S` | `t_os_sys_getsockopt`, `t_os_sys_sockopt` | `int $0x80` (getsockopt) |
| `arch/linux/t_os_sys_fcntl.i386.S` | `t_os_sys_fcntl` | `int $0x80` (fcntl) |
| `arch/linux/t_os_sys_poll.i386.S` | `t_os_sys_poll` | `int $0x80` (poll) |
| `arch/linux/t_os_sys_sig_int.i386.S` | `t_os_sys_sig_int` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_term.i386.S` | `t_os_sys_sig_term` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_hup.i386.S` | `t_os_sys_sig_hup` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr1.i386.S` | `t_os_sys_sig_usr1` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr2.i386.S` | `t_os_sys_sig_usr2` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_alrm.i386.S` | `t_os_sys_sig_alrm` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sigreturn.i386.S` | `t_os_sys_sigreturn`, `t_os_sys_signo`, `t_os_sys_sigslot`, `t_os_sys_sigact` | `int $0x80` (rt_sigreturn) |
| `arch/linux/t_os_sys_fp_get.i386.S` | `t_os_sys_fp_get`, `t_os_sys_fp_bits` | `stmxcsr`, `fnstsw` |
| `arch/linux/t_os_sys_fp_set.i386.S` | `t_os_sys_fp_set` | `fnstenv`, `fldenv`, `ldmxcsr` |
| `arch/linux/t_os_sys_open.sparc.S` | `t_os_sys_open` | `ta 0x10` (Linux system call open) |
| `arch/linux/t_os_sys_read.sparc.S` | `t_os_sys_read` | `ta 0x10` (Linux system call read) |
| `arch/linux/t_os_sys_write.sparc.S` | `t_os_sys_write` | `ta 0x10` (Linux system call write) |
| `arch/linux/t_os_sys_close.sparc.S` | `t_os_sys_close` | `ta 0x10` (Linux system call close) |
| `arch/linux/t_os_sys_lseek.sparc.S` | `t_os_sys_lseek` | `ta 0x10` (Linux system call lseek) |
| `arch/linux/t_os_sys_unlink.sparc.S` | `t_os_sys_unlink` | `ta 0x10` (Linux system call unlink) |
| `arch/linux/t_os_sys_getpid.sparc.S` | `t_os_sys_getpid` | `ta 0x10` (Linux system call getpid) |
| `arch/linux/t_os_sys_exit.sparc.S` | `t_os_sys_exit` | `ta 0x10` (Linux system call _exit) |
| `arch/linux/t_os_sys_clock_gettime.sparc.S` | `t_os_sys_clock_gettime` | `ta 0x10` (Linux system call clock_gettime) |
| `arch/linux/t_os_sys_nanosleep.sparc.S` | `t_os_sys_nanosleep` | `ta 0x10` (Linux system call nanosleep) |
| `arch/linux/t_os_sys_futex.sparc.S` | `t_os_sys_futex` | `ta 0x10` (Linux system call futex) |
| `arch/linux/t_os_sys_rt_sigaction.sparc.S` | `t_os_sys_rt_sigaction` | `ta 0x10` (Linux system call rt_sigaction) |
| `arch/linux/t_os_sys_kill.sparc.S` | `t_os_sys_kill` | `ta 0x10` (Linux system call kill) |
| `arch/linux/t_os_sys_pipe2.sparc.S` | `t_os_sys_pipe2` | `ta 0x10` (Linux system call pipe2) |
| `arch/linux/t_os_sys_socket.sparc.S` | `t_os_sys_socket` | `ta 0x10` (Linux system call socket) |
| `arch/linux/t_os_sys_bind.sparc.S` | `t_os_sys_bind` | `ta 0x10` (Linux system call bind) |
| `arch/linux/t_os_sys_listen.sparc.S` | `t_os_sys_listen` | `ta 0x10` (Linux system call listen) |
| `arch/linux/t_os_sys_accept4.sparc.S` | `t_os_sys_accept4` | `ta 0x10` (Linux system call accept4) |
| `arch/linux/t_os_sys_connect.sparc.S` | `t_os_sys_connect` | `ta 0x10` (Linux system call connect) |
| `arch/linux/t_os_sys_sendto.sparc.S` | `t_os_sys_sendto` | `ta 0x10` (Linux system call sendto) |
| `arch/linux/t_os_sys_recvfrom.sparc.S` | `t_os_sys_recvfrom` | `ta 0x10` (Linux system call recvfrom) |
| `arch/linux/t_os_sys_shutdown.sparc.S` | `t_os_sys_shutdown` | `ta 0x10` (Linux system call shutdown) |
| `arch/linux/t_os_sys_getsockopt.sparc.S` | `t_os_sys_getsockopt`, `t_os_sys_sockopt` | `ta 0x10` (Linux system call getsockopt) |
| `arch/linux/t_os_sys_fcntl.sparc.S` | `t_os_sys_fcntl` | `ta 0x10` (Linux system call fcntl) |
| `arch/linux/t_os_sys_poll.sparc.S` | `t_os_sys_poll` | `ta 0x10` (Linux system call poll) |
| `arch/linux/t_os_sys_sig_int.sparc.S` | `t_os_sys_sig_int` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_term.sparc.S` | `t_os_sys_sig_term` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_hup.sparc.S` | `t_os_sys_sig_hup` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr1.sparc.S` | `t_os_sys_sig_usr1` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr2.sparc.S` | `t_os_sys_sig_usr2` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_alrm.sparc.S` | `t_os_sys_sig_alrm` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sigreturn.sparc.S` | `t_os_sys_sigreturn`, `t_os_sys_signo`, `t_os_sys_sigslot`, `t_os_sys_sigact` | `ta 0x10` (Linux system call rt_sigreturn) |
| `arch/linux/t_os_sys_fp_get.sparc.S` | `t_os_sys_fp_get`, `t_os_sys_fp_bits` | `st %fsr` |
| `arch/linux/t_os_sys_fp_set.sparc.S` | `t_os_sys_fp_set` | `ld %fsr` |
| `arch/linux/t_os_sys_open.sparc64.S` | `t_os_sys_open` | `ta 0x6d` (Linux system call open) |
| `arch/linux/t_os_sys_read.sparc64.S` | `t_os_sys_read` | `ta 0x6d` (Linux system call read) |
| `arch/linux/t_os_sys_write.sparc64.S` | `t_os_sys_write` | `ta 0x6d` (Linux system call write) |
| `arch/linux/t_os_sys_close.sparc64.S` | `t_os_sys_close` | `ta 0x6d` (Linux system call close) |
| `arch/linux/t_os_sys_lseek.sparc64.S` | `t_os_sys_lseek` | `ta 0x6d` (Linux system call lseek) |
| `arch/linux/t_os_sys_unlink.sparc64.S` | `t_os_sys_unlink` | `ta 0x6d` (Linux system call unlink) |
| `arch/linux/t_os_sys_getpid.sparc64.S` | `t_os_sys_getpid` | `ta 0x6d` (Linux system call getpid) |
| `arch/linux/t_os_sys_exit.sparc64.S` | `t_os_sys_exit` | `ta 0x6d` (Linux system call _exit) |
| `arch/linux/t_os_sys_clock_gettime.sparc64.S` | `t_os_sys_clock_gettime` | `ta 0x6d` (Linux system call clock_gettime) |
| `arch/linux/t_os_sys_nanosleep.sparc64.S` | `t_os_sys_nanosleep` | `ta 0x6d` (Linux system call nanosleep) |
| `arch/linux/t_os_sys_futex.sparc64.S` | `t_os_sys_futex` | `ta 0x6d` (Linux system call futex) |
| `arch/linux/t_os_sys_rt_sigaction.sparc64.S` | `t_os_sys_rt_sigaction` | `ta 0x6d` (Linux system call rt_sigaction) |
| `arch/linux/t_os_sys_kill.sparc64.S` | `t_os_sys_kill` | `ta 0x6d` (Linux system call kill) |
| `arch/linux/t_os_sys_pipe2.sparc64.S` | `t_os_sys_pipe2` | `ta 0x6d` (Linux system call pipe2) |
| `arch/linux/t_os_sys_socket.sparc64.S` | `t_os_sys_socket` | `ta 0x6d` (Linux system call socket) |
| `arch/linux/t_os_sys_bind.sparc64.S` | `t_os_sys_bind` | `ta 0x6d` (Linux system call bind) |
| `arch/linux/t_os_sys_listen.sparc64.S` | `t_os_sys_listen` | `ta 0x6d` (Linux system call listen) |
| `arch/linux/t_os_sys_accept4.sparc64.S` | `t_os_sys_accept4` | `ta 0x6d` (Linux system call accept4) |
| `arch/linux/t_os_sys_connect.sparc64.S` | `t_os_sys_connect` | `ta 0x6d` (Linux system call connect) |
| `arch/linux/t_os_sys_sendto.sparc64.S` | `t_os_sys_sendto` | `ta 0x6d` (Linux system call sendto) |
| `arch/linux/t_os_sys_recvfrom.sparc64.S` | `t_os_sys_recvfrom` | `ta 0x6d` (Linux system call recvfrom) |
| `arch/linux/t_os_sys_shutdown.sparc64.S` | `t_os_sys_shutdown` | `ta 0x6d` (Linux system call shutdown) |
| `arch/linux/t_os_sys_getsockopt.sparc64.S` | `t_os_sys_getsockopt`, `t_os_sys_sockopt` | `ta 0x6d` (Linux system call getsockopt) |
| `arch/linux/t_os_sys_fcntl.sparc64.S` | `t_os_sys_fcntl` | `ta 0x6d` (Linux system call fcntl) |
| `arch/linux/t_os_sys_poll.sparc64.S` | `t_os_sys_poll` | `ta 0x6d` (Linux system call poll) |
| `arch/linux/t_os_sys_sig_int.sparc64.S` | `t_os_sys_sig_int` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_term.sparc64.S` | `t_os_sys_sig_term` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_hup.sparc64.S` | `t_os_sys_sig_hup` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr1.sparc64.S` | `t_os_sys_sig_usr1` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_usr2.sparc64.S` | `t_os_sys_sig_usr2` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sig_alrm.sparc64.S` | `t_os_sys_sig_alrm` | none: a handler body the kernel calls (one load, one store) |
| `arch/linux/t_os_sys_sigreturn.sparc64.S` | `t_os_sys_sigreturn`, `t_os_sys_signo`, `t_os_sys_sigslot`, `t_os_sys_sigact` | `ta 0x6d` (Linux system call rt_sigreturn) |
| `arch/linux/t_os_sys_fp_get.sparc64.S` | `t_os_sys_fp_get`, `t_os_sys_fp_bits` | `st %fsr` |
| `arch/linux/t_os_sys_fp_set.sparc64.S` | `t_os_sys_fp_set` | `ld %fsr` |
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
`docker/build-kernels.sh`, and for a new CPU its `t_rt_asm.<cpu>.S` above
and its `syscalls.tbl` rows. `doc-kernel-<row>` then boots it with a smoke
program. It is admitted only when the family ships our own system-call code
and no other lane already runs that ABI on a real kernel.

The C side of each lane: `arch/leon3/leon3_runtime.c` (`t_rt_write`,
`t_rt_trap`, `.bss` zeroing), `arch/leon3/cycles.c` (`t_cycles_lo`,
`t_cycles_hi`, timer start), `arch/dos/cycles.c` (`t_cycles_hi`). The DOS
runtime still runs on Open Watcom's startup code and DOS itself
(`env=hosted`); a freestanding 16-bit lane is the bare-lane work in
`docs/research/bare-16bit-lane.md`. `__interrupt` (the interrupt service
routine entry and `iret`) is the one recorded Watcom extension, in
`arch/dos/t_dos_fault16.c` only.
