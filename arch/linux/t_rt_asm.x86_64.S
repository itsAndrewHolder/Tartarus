/* @tartarus-asm arch=x86_64 reason=runtime assert output and stop without stdio or abort (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap */
/* Linux x86_64 runtime primitives declared in include/tartarus_rt_asm.h.
 * t_rt_write: write(2) by raw syscall; fd, buf and n are already in
 *   %edi, %rsi and %rdx; the result (byte count or -errno) is left in %rax.
 * t_rt_trap: ud2 raises SIGILL; it never returns. */
    .text
    .globl t_rt_write
    .type t_rt_write, @function
t_rt_write:
    movl $1, %eax
    syscall
    ret
    .size t_rt_write, .-t_rt_write

    .globl t_rt_trap
    .type t_rt_trap, @function
t_rt_trap:
    ud2
    .size t_rt_trap, .-t_rt_trap

    .section .note.GNU-stack,"",@progbits
