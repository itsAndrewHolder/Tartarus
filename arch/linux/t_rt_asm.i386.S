/* @tartarus-asm arch=i386 reason=runtime assert output and stop without stdio or abort (CP 3.5, Q39) symbols=t_rt_write,t_rt_trap */
/* Linux i386 runtime primitives declared in include/tartarus_rt_asm.h
 * (CP 7.13d: the i386-kernel lane links the hosted runtime).
 * t_rt_write: write(2) by raw system call 4 through int $0x80; the stack
 *   arguments fd, buf and n are loaded into %ebx, %ecx and %edx (%ebx is
 *   saved and restored); the result (byte count or -errno) is left in %eax.
 * t_rt_trap: ud2 raises SIGILL; it never returns. */
    .text
    .globl t_rt_write
    .type t_rt_write, @function
t_rt_write:
    pushl %ebx
    movl 8(%esp), %ebx
    movl 12(%esp), %ecx
    movl 16(%esp), %edx
    movl $4, %eax
    int $0x80
    popl %ebx
    ret
    .size t_rt_write, .-t_rt_write

    .globl t_rt_trap
    .type t_rt_trap, @function
t_rt_trap:
    ud2
    .size t_rt_trap, .-t_rt_trap

    .section .note.GNU-stack,"",@progbits
