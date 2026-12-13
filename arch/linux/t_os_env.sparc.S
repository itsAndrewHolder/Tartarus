/* @tartarus-asm arch=sparc reason=POSIX startup environment vector access symbols=t_host_env_entry */
/* C89 has no environ declaration. Return environ[index] in o0. Scratch o1-o3. */
    .text
    .align 4
    .global t_host_env_entry
    .type t_host_env_entry, #function
t_host_env_entry:
    sethi %hi(environ), %o1
    ld [%o1 + %lo(environ)], %o1
    cmp %o1, 0
    be 2f
     sll %o0, 2, %o2
    ld [%o1 + %o2], %o1
2:  retl
     mov %o1, %o0
    .size t_host_env_entry, .-t_host_env_entry
    .section .note.GNU-stack,"",@progbits
