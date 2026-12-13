/* @tartarus-asm arch=sparc64 reason=POSIX startup environment vector access symbols=t_host_env_entry */
/* C89 has no environ declaration. Return environ[index] in o0. Scratch o1-o3. */
    .text
    .align 4
    .global t_host_env_entry
    .type t_host_env_entry, #function
t_host_env_entry:
    sethi %pc22(_GLOBAL_OFFSET_TABLE_-8), %o1
    or %o1, %pc10(_GLOBAL_OFFSET_TABLE_-4), %o1
    rd %pc, %o2
    add %o1, %o2, %o1
    sethi %gdop_hix22(environ), %o2
    xor %o2, %gdop_lox10(environ), %o2
    ldx [%o1 + %o2], %o1, %gdop(environ)
    ldx [%o1], %o1
    cmp %o1, 0
    be %xcc, 2f
     sll %o0, 3, %o2
    ldx [%o1 + %o2], %o1
2:  retl
     mov %o1, %o0
    .size t_host_env_entry, .-t_host_env_entry
    .section .note.GNU-stack,"",@progbits
