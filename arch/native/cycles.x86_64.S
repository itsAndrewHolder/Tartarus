/* @tartarus-asm arch=x86_64 reason=read the x86 TSC without inline assembly symbols=t_cycles_lo,t_cycles_hi
 * RDTSC reads the counter into EDX:EAX. Returns one word in EAX and
 * clobbers EDX, which is caller-saved under the x86-64 and i386 ABIs.
 * LFENCE bounds the read on CPUs with execution-serializing LFENCE.
 * Requires SSE2 on i386. ISO C89 has no instruction-level timer access.
 */
    .text
    .globl t_cycles_lo
    .type t_cycles_lo, @function
t_cycles_lo:
    lfence
    rdtsc
    lfence
    ret
    .size t_cycles_lo, .-t_cycles_lo

    .globl t_cycles_hi
    .type t_cycles_hi, @function
t_cycles_hi:
    lfence
    rdtsc
    lfence
    movl %edx, %eax
    ret
    .size t_cycles_hi, .-t_cycles_hi

    .section .note.GNU-stack,"",@progbits
