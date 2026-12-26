/* @tartarus-asm arch=x86_64 reason=fixture for isolated assembly (CP 3.4) symbols=t_asm_add32 */
	.text
	.globl	t_asm_add32
	.type	t_asm_add32, @function
t_asm_add32:
	endbr64
	movl	%edi, %eax
	addl	%esi, %eax
	ret
	.size	t_asm_add32, .-t_asm_add32
	.section	.note.GNU-stack,"",@progbits
	.section	.note.gnu.property,"a"
	.balign	8
	.long	4, 16, 5
	.asciz	"GNU"
	.long	0xc0000002, 4, 1, 0
