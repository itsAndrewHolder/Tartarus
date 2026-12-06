/* @tartarus-asm arch=x86_64 reason=fixture for isolated assembly (CP 3.4) symbols=adcl_hidden_add */
	.text
	.globl	adcl_hidden_add
	.type	adcl_hidden_add, @function
adcl_hidden_add:
	movl	%edi, %eax
	addl	%esi, %eax
	ret
	.size	adcl_hidden_add, .-adcl_hidden_add
	.section	.note.GNU-stack,"",@progbits
