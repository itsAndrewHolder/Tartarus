/* @tartarus-asm arch=sparc64 reason=runtime assert output and stop without stdio or abort (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap */
/* Linux SPARC64 (qemu-sparc64, and the sun4u kernel of L3-kernel) runtime
 * primitives declared in include/tartarus_rt_asm.h (CP 7.13e).
 * t_rt_write: write(2) through the 64-bit system call trap (ta 0x6d, call
 *   number 4 in %g1); fd, buf and n (an unsigned long, a full register)
 *   are already in %o0..%o2. The kernel sets the carry of the 64-bit
 *   condition codes (%xcc) on error and leaves errno in %o0, returned
 *   negated.
 * t_rt_trap: illtrap raises SIGILL; it never returns. */
    .text
    .align 4
    .global t_rt_write
    .type t_rt_write, #function
t_rt_write:
    mov 4, %g1
    ta 0x6d
    bcc %xcc, 1f
    nop
    sub %g0, %o0, %o0
1:
    retl
    nop
    .size t_rt_write, .-t_rt_write

    .align 4
    .global t_rt_trap
    .type t_rt_trap, #function
t_rt_trap:
    illtrap 0
    .size t_rt_trap, .-t_rt_trap

    .section .note.GNU-stack,"",@progbits
