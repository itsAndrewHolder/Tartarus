/* @tartarus-asm arch=x86_64 reason=POSIX startup environment vector access symbols=t_host_env_entry */
/* C89 has no environ declaration. Return environ[index] in rax, clobber rdi. */
    .text
    .globl t_host_env_entry
    .type t_host_env_entry, @function
t_host_env_entry:
    movq environ@GOTPCREL(%rip), %rax
    movq (%rax), %rax
    testq %rax, %rax
    je 1f
    movl %edi, %edi
    movq (%rax,%rdi,8), %rax
1:  ret
    .size t_host_env_entry, .-t_host_env_entry
    .section .note.GNU-stack,"",@progbits
