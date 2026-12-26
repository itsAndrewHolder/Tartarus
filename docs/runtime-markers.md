# Runtime markers

Marker lines are the contract between guest runtimes and host gates. A runtime prints them on its serial port or stdout/stderr. The gates parse them into diagnostics.

## TARTARUS_ASSERT

```
"TARTARUS_ASSERT site=" eight_hex_digits LF
```

- `t_assert_fail(t_u32 site)` writes the site marker through the lane runtime and traps. DOS and LEON3 send LF as CR LF.
- `gates.ParseAssertMarker` uses the build’s `assert_sites.json` table to resolve the original file, line and condition. A raw build reports site zero, which identifies the assertion failure without a source location.
- DOS reports `T-L2-DOS-ASSERT` and bare-metal LEON3 reports `T-L3-SPARC-ASSERT`. Hosted lanes keep their own rule IDs. The located diagnostic uses a slice-relative path and the message `assertion failed: <expr>`.

## T_DIFF

```
"T_DIFF:" tag "=" ["-"] digits LF
```

Printed by `t_emit_u32`/`t_emit_i32` in all three runtimes; collected by `ExtractDiffLines` (`internal/gates/diff.go`) and compared across architectures by `L4-diff-exec` (`T-L4-DIFF-DIVERGENCE`).

## T_DOS_CANARY_CORRUPT

```
"T_DOS_CANARY_CORRUPT" LF
```

Printed by the DOS runtime's sentinel check when `main` returns or the program stops through `t_rt_halt` (CP 9.13h; there without the two sentinels on the stack of the runtime's `main`, which CP 13.20 moves); consumed by `L2-dos` (`internal/gates/layer2.go`) as `T-L2-DOS-CANARY`.

## T_DOS_FAULT

```
"T_DOS_FAULT:" name " cs=" 4HEXDIG " ip=" 4HEXDIG " base=" 4HEXDIG LF
name = "DIV_BY_ZERO"
```

Printed by `t_dos_report_fault` in `arch/dos/tartarus_dos_runtime.c`, called from the INT 0 handler in `arch/dos/t_dos_fault16.c` (16-bit lane only; the 32-bit DOS/32A lane links the no-op `t_dos_fault32.c`). `base` is the load segment (PSP + 0x10), so `(cs - base) * 16 + ip` is the address in the wlink map. The runtime halts QEMU with exit code 0x12 and never returns to the faulting instruction. Consumed by `dosFaultDiagnostic` (`internal/gates/watcommap.go`) as `T-L2-DOS-FAULT` (checked before the timeout branch): function and module from the map (`option map`), `file`/`line` from the object's OMF line records (`-d1`, read with `dmpobj`). A 32-bit crash or timeout is reported with the prefix "unlocated (no fault handler in 32-bit mode)".

## T_DOS_EXIT

```
"T_DOS_EXIT:" ["-"] digits LF
```

Printed by `t_dos_finish` in `arch/dos/tartarus_dos_runtime.c`, the one end of a program: a return from main and `t_rt_halt` both take it, and it checks the canaries first (CP 9.13h). A missing marker is a crash: `T-L2-DOS-CRASH`; a status other than the program's `test_exit`: `T-L2-DOS-RUNTIME`.

The program under test cannot say this for its runtime (CP 9.13h, `internal/gates/exittoken.go`): the gate writes a random word of the same length over `T_DOS_EXIT` in a copy of the linked program and reads the last whole line that ends in that word and a number. A program that holds the text itself, in a second place, is refused (`T-L2-DOS-RUNTIME`).

## T_LEON3_TRAP

```
"T_LEON3_TRAP:" name " pc=0x" 8HEXDIG LF
name = "STACK_OVERFLOW" / "UNALIGNED_ACCESS" / "FP_EXCEPTION"
     / "DATA_ACCESS_FAULT" / "DIV_BY_ZERO" / "TRAP_0x" 8HEXDIG
```

Printed by `t_leon3_report_trap` in `arch/leon3/leon3_runtime.c`; consumed by `leon3TrapRe` in `internal/gates/layer3.go` as `T-L3-SPARC-TRAP` (checked before the assert marker). Every trap other than the window traps reaches it through `crt0.S`'s one fatal path with its SPARC trap type (CP 8.21c); `STACK_OVERFLOW` is the window-overflow handler finding the trapped code's newest frame below the running stack's lowest byte, with the PC of the overflowing `save`. That address is the word `t_leon3_stack_limit`: the main stack's end (`_stack_limit`) at the start, and `core/t_ctx` changes it together with the stack (CP 9.14).

## T_LEON3_EXIT

```
"T_LEON3_EXIT:" ["-"] digits LF
```

Printed by `t_leon3_finish` in `arch/leon3/leon3_runtime.c`, for a return from main and for `t_rt_halt`. Missing: `T-L3-SPARC-BOOT`; another status than `test_exit`: `T-L3-SPARC-RUNTIME`. The gate puts a random word in its place, as for `T_DOS_EXIT` (CP 9.13h). The text is an array of its own that goes to another file: the compiler must not know a character of it, and the linker must not merge it with an equal literal of the program.

## T_OS_LEAK

```
"T_OS_LEAK:" nonzero-digit { digit } LF
```

Printed by `t_os_halt` (CP 8.21a) to `T_OS_STDERR` (the console on uart) when it has to close n > 0 handles the program left open, before the exit marker or `_exit`. The count has no padding and is never 0 (no line is printed then). Every lane gate that runs a test program reads it, L2-dos included (`osLeakCount` in `sanlocate.go`): a count other than the program's `open_at_halt` (default 0) is `T-L4-HANDLE-LEAK`.

## Rules every runtime follows

1. Prefixes match byte for byte. Hosts tolerate text before a marker.
2. A marker occupies one line, terminated by LF or CR LF.
3. A runtime prints a marker only for an event that occurred. Each run prints at most one exit marker.

`TestRtAssertGoldenBytes` checks the assertion marker bytes, partial writes and the trap. `TestRuntimesKeepMarker` checks the marker prefixes in native, guest and export runtimes.

## T_KERNEL_BOOT, T_KERNEL_EXIT, T_KERNEL_SIGNAL, T_KERNEL_FAILED, T_KERNEL_DONE

```
"T_KERNEL_BOOT:" digits SP release SP machine SP token LF
"T_KERNEL_EXIT:" program ":" digits SP token LF
"T_KERNEL_SIGNAL:" program ":" digits SP token LF
"T_KERNEL_FAILED:" program ":" digits SP token LF
"T_KERNEL_DONE" SP token LF
program = "/t/" 1*(ALPHA / DIGIT / "_" / "." / "+" / "-")
release = 1*VCHAR   ; the running kernel's uname release, "6.18.67"
machine = 1*VCHAR   ; its uname machine, "sparc64" or "i686"
token   = 16HEXDIG  ; drawn by the gate for this one boot
```

Printed by `arch/kernel/t_kernel_init.c`, the guest init of the real-kernel lanes (gate `L3-kernel`, CP 7.13d), on the row's output port: the guest's second serial port where the kernel registers one (kernel messages go to the first), else the console of a kernel booted silent. Init starts every marker on a fresh line, so a program that ends without a line end does not swallow its marker. Every marker ends with the boot's token: the gate draws it (`kernelToken`), hands it to init as its first argument and tells no program, and a line is a marker only when it carries that token, so a line a test program prints, a `T_KERNEL_EXIT` of its own included, is program output and never init's word on how the program ended. `T_KERNEL_BOOT` carries the number of programs and the running kernel's own release and machine names (the doctor probe `doc-kernel-<row>` requires the release the lane registry pins) and comes once, before the first program; each program then ends with `T_KERNEL_EXIT` (its exit status), `T_KERNEL_SIGNAL` (the number of the signal that killed it, in the guest's numbering) or `T_KERNEL_FAILED` (init could not start a process for it: its digits are 1 when no child could be started or waited for and 2 when init was not process 1, which since CP 8.21 tells a child from its parent by its process id and so runs no program); `T_KERNEL_DONE` follows the last. A program's own output, its `T_DIFF` lines included, is what lies between the previous marker and its own. Consumed by `parseKernelOutput` in `internal/gates/kernel.go`: no `T_KERNEL_BOOT` is `T-L3-KERNEL-BOOT`, as is `T_KERNEL_FAILED`; a program with no end marker (the boot ran over its budget or ended early) is `T-L3-KERNEL-TIMEOUT`; a status other than the program's `test_exit` on a clean run is `T-TEST-EXIT`; any other unexpected end (a signal, an assert, an undeclared status) is `T-L3-KERNEL-RUNTIME`.

## Linux assembly capabilities (CP 8.21b)

Since CP 8.21b each Linux CPU has one assembly file, `arch/linux/t_os_sys.<cpu>.S`, generated by `internal/osgen`; everything else is C. Each capability it keeps, or that moved to C, and the test that proves it on its lanes (`scripts/asm-inventory.sh` counts the files and lines):

| Capability | Where it lives now | Test | Lanes |
| :- | :- | :- | :- |
| All 27 seam system calls (libc path, write-only profile, all-system-call profile) | generic entry `t_os_sys_call` + typed labels; C bindings `core/t_os/t_os_sys_<fn>_sys.c` | `TestThunkTraceEqualsLibcTrace` | x86_64, i386 (host) |
| The same calls on SPARC and on real kernels | same | `TestOsThunksSparcE2E`, `TestKernelLanesE2E` | sparc-user, sparc64-user, i386/sparc/sparc64-kernel |
| Sockets, poll, fcntl, `SOL_SOCKET`/`SO_ERROR` | bindings + `t_os_sys_sockopt` | `TestOsSockets` | x86_64, i386 |
| Signal round trip for all six flag signals, restorer, default and ignore records | handler entries + shared body, `t_os_sys_sigreturn`, `t_os_sys_sigact` | `TestOsSignals`, the trace test's signal rows | x86_64, i386; SPARC and kernels in the e2e tests above |
| FP rounding mode, exception flags, flush-to-zero | `t_os_sys_fp_get`/`fp_set`, `t_os_sys_fp_bits` | `TestOsFpEnv` | x86_64, i386 |
| Clocks, sleep, futex wait and wake | bindings | `TestOsClocks` | x86_64 |
| Environment read (`environ` weak; NULL or unlinked reads as no entry) | `t_host_env_entry` | `TestHostEnvEntryReadsLaunchEnvironment`, `TestHostCatByteForByte` | x86_64, i386 |
| Cycle counter (`rdtsc` between `lfence`s) | `t_cycles_lo`/`t_cycles_hi` (x86_64 file) | `TestNativeCycleCounterNondecreasing`, `TestCycleSourcesInAttestationList` | x86_64 lanes, export |
| Runtime write and trap marker | `t_rt_write` (joins the entry's trap), `t_rt_trap` | `TestRtAssertGoldenBytes`, `TestAssertTrapIsAssertClass` | every Linux lane |
| Sanitizer system-call hooks | `arch/linux/san/t_os_sys_k_san.c` wraps every typed label (renamed `_raw` by objcopy) | `TestThunkSanitizerE2E`, `TestThunkSanWrapPaths` | L4-asan-ubsan, L4-msan, L4-tsan (L4-tysan unwrapped) |
| Kernel init system calls | `t_kernel_sys_*` labels at the same entry | `TestKernelLanesE2E`, `TestKernelLaneSelection` | i386/sparc/sparc64-kernel |

## DOS and LEON3 runtime capabilities (CP 8.21c)

Since CP 8.21c the DOS lanes have no assembly (the port kit is `arch/dos/t_rt_port.c`, the timer `arch/dos/cycles.c`; `docs/port-kit.md`), and LEON3's `crt0.S` keeps only the trap table, the window handlers, the entry up to the first stack, the halt and the trap-enable entry. Each capability and the test that proves it on its lanes:

| Capability | Where it lives now | Test | Lanes |
| :- | :- | :- | :- |
| Timing counter: BIOS tick word (device object) and PIT latch, read again on a tick, interrupts on | `t_cycles_lo`/`t_cycles_hi` in `arch/dos/cycles.c`; `t_devices_<lane>.obj` from `internal/devmap` | `TestDoctorE2E` (`doc-freedos-qemu`, both models), `TestBIOSTick`, `TestWatcomOMF`, `TestCycleSourcesInAttestationList` | dos16, dos32, export |
| COM1 output (`T_DIFF`, `T_DOS_EXIT`, assert markers), '\n' as CR LF | `t_rt_write` in `arch/dos/t_rt_port.c` | `TestDoctorE2E`, `TestPositiveExamplesE2E`, `TestPortKit/one_console_loop_per_lane` | dos16, dos32 |
| Trap: exit code 13h on the QEMU exit port (`T-L2-DOS-ASSERT`) | `t_rt_trap` in `arch/dos/t_rt_port.c` | `TestGuestAssertLocatedE2E` (16-bit and the 32-bit fallback), `TestNegativeFixturesE2E` (`67_guest_assert_located`, `99_dos32_int_width`) | dos16, dos32 |
| Port I/O and DOS exit (QEMU halt codes 10h, 11h, 20h, 12h) | `t_port_in8`/`t_port_out8`/`t_dos_exit` in `arch/dos/t_rt_port.c` | `TestDoctorE2E`, `TestNegativeFixturesE2E` (`16_dos_canary`, `138_dos_halt_canary`) | dos16, dos32 |
| Divide-error vector and `T_DOS_FAULT` | `t_dos_set_vector` in `arch/dos/t_rt_port.c`, handler in `t_dos_fault16.c` | `TestDosFaultLocatedE2E`, `TestNegativeFixturesE2E` (`68_dos_div_located`), `TestDos32Unlocated` | dos16 (dos32 unlocated) |
| Only the declared port kit touches ports or DOS | `docs/port-kit.md` C rows | `TestPortKit/port_kit_c`, `TestPortKit/no_hidden_toolchain_io` | DOS |
| LEON3 timing counter | `arch/leon3/cycles.c` | `TestDoctorE2E` (`doc-sparc-leon3`) | leon3-bare |
| Register-window overflow and underflow | `_trap_win_ovf`/`_trap_win_unf` in `crt0.S` | `TestDoctorE2E` (`doc-sparc-leon3`: 20 nested calls must sum to 210), every LEON3 run | leon3-bare |
| Fatal traps (`T-L3-SPARC-TRAP`): unaligned access, and every other trap type through the same path | trap table and `_fatal_trap` in `crt0.S`, report in `t_leon3_report_trap` | `TestNegativeFixturesE2E` (`18_sparc_unaligned`, `62_leon3_trap_located`), `TestDoctorE2E` | leon3-bare |
| `STACK_OVERFLOW` (newest frame below `t_leon3_stack_limit`) | `_trap_win_ovf` in `crt0.S` | `TestDoctorE2E` (`doc-sparc-leon3` stack probe); `testdata/negative/164_ctx_stack_too_small` (a coroutine's stack) | leon3-bare |
| No trap handler before static storage is set up; C with traps off stays within the register windows | ET clear at entry, `t_leon3_enable_traps` after `.bss`; DOS installs its one vector from the runtime's `main` | `TestPortKit/trap_order` | leon3-bare, dos16 |
| Exit markers `T_LEON3_EXIT` and `T_DOS_EXIT` | `t_leon3_finish`, `t_dos_finish` | `TestPositiveExamplesE2E`, `TestDoctorE2E`, `TestExitToken`, `TestNegativeFixturesE2E` (`136_forged_exit_marker`, `137_built_exit_marker`) | leon3-bare |
