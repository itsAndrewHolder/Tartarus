/* @tartarus-asm arch=sparc64 reason=fixture for the frame of an assembly function (CP 9.14a) symbols=t_frame_fill */
	.section .text.t_frame_fill,"ax",@progbits
	.align	4
	.globl	t_frame_fill
t_frame_fill:
	tst	%o1
	be	2f
	mov	%o1, %o3
1:	st	%o2, [%o0]
	subcc	%o3, 1, %o3
	bne	1b
	add	%o0, 4, %o0
2:	retl
	mov	%o1, %o0
	.section .note.GNU-stack,"",@progbits
