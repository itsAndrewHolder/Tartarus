/* @tartarus-asm arch=i386 reason=fixture for the frame of an assembly function (CP 9.14a) symbols=t_frame_fill */
	.text
	.globl	t_frame_fill
	.type	t_frame_fill, @function
t_frame_fill:
	movl	4(%esp), %edx
	movl	8(%esp), %ecx
	movl	12(%esp), %eax
	testl	%ecx, %ecx
	je	2f
1:	movl	%eax, (%edx)
	addl	$4, %edx
	decl	%ecx
	jne	1b
2:	movl	8(%esp), %eax
	ret
	.size	t_frame_fill, .-t_frame_fill
	.section	.note.GNU-stack,"",@progbits
