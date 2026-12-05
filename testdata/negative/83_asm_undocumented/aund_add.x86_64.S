/* add two 32-bit values */
	.text
	.globl	aund_add
	.type	aund_add, @function
aund_add:
	movl	%edi, %eax
	addl	%esi, %eax
	ret
	.size	aund_add, .-aund_add
	.section	.note.GNU-stack,"",@progbits
