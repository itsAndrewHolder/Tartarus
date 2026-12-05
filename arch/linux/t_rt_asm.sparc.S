/* @tartarus-asm arch=sparc reason=runtime assert output and stop without stdio or abort (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap */
/* Linux SPARC32 (qemu-sparc32plus) runtime primitives declared in
 * include/tartarus_rt_asm.h.
 * t_rt_write: write(2) through the 32-bit system call trap (ta 0x10, call
 *   number 4 in %g1); fd, buf and n are already in %o0..%o2. The kernel sets
 *   the carry flag on error and leaves errno in %o0, returned negated.
 * t_rt_trap: unimp raises SIGILL; it never returns. */
    .text
    .align 4
    .global t_rt_write
    .type t_rt_write, #function
t_rt_write:
    mov 4, %g1
    ta 0x10
    bcc 1f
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
    unimp 0
    .size t_rt_trap, .-t_rt_trap

    .section .note.GNU-stack,"",@progbits
