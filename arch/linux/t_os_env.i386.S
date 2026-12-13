/* @tartarus-asm arch=i386 reason=POSIX startup environment vector access symbols=t_host_env_entry */
/* C89 has no environ declaration. Return environ[index] in eax, clobber ecx. */
    .text
    .globl t_host_env_entry
    .type t_host_env_entry, @function
t_host_env_entry:
    call 1f
1:  popl %eax
    addl $_GLOBAL_OFFSET_TABLE_+(.-1b), %eax
    movl environ@GOT(%eax), %eax
    movl (%eax), %eax
    testl %eax, %eax
    je 2f
    movl 4(%esp), %ecx
    movl (%eax,%ecx,4), %eax
2:  ret
    .size t_host_env_entry, .-t_host_env_entry
    .section .note.GNU-stack,"",@progbits
