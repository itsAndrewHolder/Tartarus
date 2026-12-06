/* @tartarus-asm arch=x86_64 reason=fixture for isolated assembly (CP 3.4) symbols=t_asm_add32 */
	.text
	.globl	t_asm_add32
	.type	t_asm_add32, @function
t_asm_add32:
	movl	%edi, %eax
	addl	%esi, %eax
	ret
	.size	t_asm_add32, .-t_asm_add32
	.section	.note.GNU-stack,"",@progbits
