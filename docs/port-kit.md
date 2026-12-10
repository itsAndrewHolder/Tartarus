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
`arch/` and their exported symbols to equal this table, and
`TestPortKit/no_hidden_toolchain_io` requires runtime C to call none of
those library routines.

| File | Symbols | Instructions C has no syntax for |
| :- | :- | :- |
| `arch/linux/t_rt_asm.x86_64.S` | `t_rt_write`, `t_rt_trap` | `syscall` (write), `ud2` |
| `arch/linux/t_rt_asm.sparc.S` | `t_rt_write`, `t_rt_trap` | `ta 0x10` (Linux system call), `unimp` |
| `arch/native/cycles.x86_64.S` | `t_cycles_lo`, `t_cycles_hi` | `rdtsc`, `lfence` |
| `arch/dos/t_rt_asm.asm` | `t_rt_write`, `t_rt_trap`, `t_port_in8`, `t_port_out8`, `t_dos_exit`, `t_dos_set_vector` | `in`, `out` (COM1, QEMU exit port), `int 21h` (exit, set vector) |
| `arch/dos/cycles.asm` | `t_cycles_lo` | `cli`, `out 43h`, `in 40h` (PIT latch) with flags saved |
| `arch/leon3/crt0.S` | `_start`, `_trap_table`, `_leon3_halt` | trap table, `%psr`/`%wim`/`%tbr` writes, window overflow and underflow handlers, `rett`, `ta 0`, stack set-up before C |

The C side of each lane: `arch/leon3/leon3_runtime.c` (`t_rt_write`,
`t_rt_trap`, `.bss` zeroing), `arch/leon3/cycles.c` (`t_cycles_lo`,
`t_cycles_hi`, timer start), `arch/dos/cycles.c` (`t_cycles_hi`). The DOS
runtime still runs on Open Watcom's startup code and DOS itself
(`env=hosted`); a freestanding 16-bit lane is the bare-lane work in
`docs/research/bare-16bit-lane.md`. `__interrupt` (the interrupt service
routine entry and `iret`) is the one recorded Watcom extension, in
`arch/dos/t_dos_fault16.c` only.
