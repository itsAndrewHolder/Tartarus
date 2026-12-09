/* @tartarus-asm arch=sparc reason=read the bare-metal GPTIMER counter symbols=t_cycles_lo,t_cycles_hi
 * The linker maps Timer 1's value register. Startup sets a full-width
 * auto-reloading downcounter. Complement it for increasing ticks modulo
 * 2^32. Clobbers only %o0 (the result). C89 has no portable MMIO access.
 */
    .text
    .align 4
    .globl t_cycles_lo
    .type t_cycles_lo, #function
t_cycles_lo:
    set _gptimer_tick_value, %o0
    ld [%o0], %o0
    retl
    xnor %o0, %g0, %o0
    .size t_cycles_lo, .-t_cycles_lo

    .globl t_cycles_hi
    .type t_cycles_hi, #function
t_cycles_hi:
    retl
    clr %o0
    .size t_cycles_hi, .-t_cycles_hi

    .section .note.GNU-stack,"",@progbits
