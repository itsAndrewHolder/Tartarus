/* @tartarus-asm arch=x86_64 reason=fixture for the landing mark (CP 9.14) symbols=step_up,step_down */
    .text
    .globl step_up, step_down
step_up:
    endbr64
    leal 1(%rdi), %eax
    ret
step_down:
    leal -1(%rdi), %eax
    ret
    .section .note.GNU-stack,"",@progbits
    .section .note.gnu.property,"a"
    .balign 8
    .long 4, 16, 5
    .asciz "GNU"
    .long 0xc0000002, 4, 1, 0
