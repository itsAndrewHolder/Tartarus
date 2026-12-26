/* @tartarus-asm arch=x86_64 reason=fixture for the frame of an assembly function (CP 9.14a) symbols=t_frame_fill */
	.text
	.globl	t_frame_fill
	.type	t_frame_fill, @function
t_frame_fill:
	endbr64
	movl	%esi, %eax
	testl	%esi, %esi
	je	2f
1:	movl	%edx, (%rdi)
	addq	$4, %rdi
	decl	%esi
	jne	1b
2:	ret
	.size	t_frame_fill, .-t_frame_fill
	.section	.note.GNU-stack,"",@progbits
	.section	.note.gnu.property,"a"
	.balign	8
	.long	4, 16, 5
	.asciz	"GNU"
	.long	0xc0000002, 4, 1, 0
