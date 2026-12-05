/* @tartarus-asm arch=sparc reason=runtime assert output and stop on the bare-metal LEON3 lane (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap */
/* LEON3 runtime primitives declared in include/tartarus_rt_asm.h. Leaf
 * routines: they use only %o0..%o5 and %g1.
 * t_rt_write: sends n bytes of buf (%o1, %o2; fd in %o0 is ignored) to
 *   APBUART0 (data 0x80000100, status 0x80000104), each after a bounded
 *   wait for the transmitter hold register (status bit 0x4); '\n' goes out
 *   as "\r\n", as uart_putc does. The caller enables the transmitter
 *   (uart_init). Returns n.
 * t_rt_trap: jumps to _leon3_halt (crt0.S), the lane's existing halt; it
 *   never returns. */
    .text
    .align 4
    .global t_rt_write
    .type t_rt_write, #function
t_rt_write:
    mov %o2, %o4
1:
    cmp %o4, 0
    be 9f
    nop
    ldub [%o1], %o0
    mov %o0, %o5
    cmp %o0, 10
    bne 2f
    nop
    mov 13, %o5
2:
    set 100000, %o3
3:
    sethi %hi(0x80000000), %g1
    ld [%g1 + 0x104], %g1
    andcc %g1, 4, %g0
    bne 4f
    nop
    subcc %o3, 1, %o3
    bne 3b
    nop
4:
    sethi %hi(0x80000000), %g1
    st %o5, [%g1 + 0x100]
    cmp %o5, %o0
    bne,a 2b
    mov %o0, %o5
    add %o1, 1, %o1
    sub %o4, 1, %o4
    ba 1b
    nop
9:
    retl
    mov %o2, %o0
    .size t_rt_write, .-t_rt_write

    .align 4
    .global t_rt_trap
    .type t_rt_trap, #function
t_rt_trap:
    sethi %hi(_leon3_halt), %g1
    jmp %g1 + %lo(_leon3_halt)
    nop
    .size t_rt_trap, .-t_rt_trap
