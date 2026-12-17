/* (b) Hand-written i386 assembly (cdecl) for the CP 8.21f near-assembly
 * experiment. Test data only: never shipped, never linked into a slice.
 * The i386-gcc lane's C is built with -msse2, so SSE2 is fair game here.
 *
 * copy:    0-15 B overlapping GPR/SSE2 moves, 16-64 B overlapping SSE2
 *          moves, 65-2047 B a 32-byte SSE2 loop plus an overlapping tail,
 *          from 2048 B rep movsb.
 * add8:    one add/adc chain over the 8 32-bit limbs.
 * addmul8: 8 32x32 mull with add/adc carry propagation.
 * sha:     scalar rounds (na_sha_asm): the schedule W[t] + K[t] computed
 *          first into 64 stack words, e and a held in registers, b c d f g
 *          h in six stack slots renamed per round and read as memory
 *          operands, b^c carried for Maj, each Sigma from two rotated
 *          copies (dependency depth 3). Seven GPRs cannot hold the eight
 *          working variables. (Two earlier versions, all eight in stack
 *          slots and then nested rotates, lost to the twin; Andrew's scope
 *          asked for a better one.)
 * na_sha_ni: the SHA extensions, an ISA kernel the lane's C cannot reach,
 *          ported from asm_x86_64.S to xmm0-xmm7 with the saved state and
 *          the byte-flip mask in memory.
 */
	.text

	.globl	na_tsc_lo
	.type	na_tsc_lo, @function
na_tsc_lo:
	lfence
	rdtsc
	lfence
	ret
	.size	na_tsc_lo, .-na_tsc_lo

	.globl	na_tsc_hi
	.type	na_tsc_hi, @function
na_tsc_hi:
	lfence
	rdtsc
	lfence
	movl	%edx, %eax
	ret
	.size	na_tsc_hi, .-na_tsc_hi

/* void na_spin(t_u32 n): n iterations of a dependent dec/jnz chain, one
 * core cycle each; the driver times it to turn TSC ticks into core cycles. */
	.globl	na_spin
	.type	na_spin, @function
	.p2align 4
na_spin:
	movl	4(%esp), %ecx
1:	decl	%ecx
	jnz	1b
	ret
	.size	na_spin, .-na_spin

/* void na_copy_asm(t_u8 *dst, const t_u8 *src, t_u32 n) */
	.globl	na_copy_asm
	.type	na_copy_asm, @function
	.p2align 4
na_copy_asm:
	pushl	%esi
	pushl	%edi
	movl	12(%esp), %edi
	movl	16(%esp), %esi
	movl	20(%esp), %ecx
	cmpl	$16, %ecx
	jb	.Lc_lt16
	cmpl	$32, %ecx
	ja	.Lc_gt32
	movdqu	(%esi), %xmm0
	movdqu	-16(%esi,%ecx), %xmm1
	movdqu	%xmm0, (%edi)
	movdqu	%xmm1, -16(%edi,%ecx)
	jmp	.Lc_ret
.Lc_gt32:
	cmpl	$64, %ecx
	ja	.Lc_gt64
	movdqu	(%esi), %xmm0
	movdqu	16(%esi), %xmm1
	movdqu	-32(%esi,%ecx), %xmm2
	movdqu	-16(%esi,%ecx), %xmm3
	movdqu	%xmm0, (%edi)
	movdqu	%xmm1, 16(%edi)
	movdqu	%xmm2, -32(%edi,%ecx)
	movdqu	%xmm3, -16(%edi,%ecx)
	jmp	.Lc_ret
.Lc_gt64:
	cmpl	$2048, %ecx
	jae	.Lc_rep
	movdqu	-32(%esi,%ecx), %xmm2
	movdqu	-16(%esi,%ecx), %xmm3
	leal	-32(%edi,%ecx), %eax
	shrl	$5, %ecx
.Lc_loop:
	movdqu	(%esi), %xmm0
	movdqu	16(%esi), %xmm1
	movdqu	%xmm0, (%edi)
	movdqu	%xmm1, 16(%edi)
	addl	$32, %esi
	addl	$32, %edi
	decl	%ecx
	jnz	.Lc_loop
	movdqu	%xmm2, (%eax)
	movdqu	%xmm3, 16(%eax)
	jmp	.Lc_ret
.Lc_rep:
	rep movsb
	jmp	.Lc_ret
.Lc_lt16:
	cmpl	$8, %ecx
	jb	.Lc_lt8
	movq	(%esi), %xmm0
	movq	-8(%esi,%ecx), %xmm1
	movq	%xmm0, (%edi)
	movq	%xmm1, -8(%edi,%ecx)
	jmp	.Lc_ret
.Lc_lt8:
	cmpl	$4, %ecx
	jb	.Lc_lt4
	movl	(%esi), %eax
	movl	-4(%esi,%ecx), %edx
	movl	%eax, (%edi)
	movl	%edx, -4(%edi,%ecx)
	jmp	.Lc_ret
.Lc_lt4:
	testl	%ecx, %ecx
	jz	.Lc_ret
	movzbl	(%esi), %eax
	movzbl	-1(%esi,%ecx), %edx
	movb	%al, (%edi)
	movb	%dl, -1(%edi,%ecx)
	shrl	$1, %ecx
	movzbl	(%esi,%ecx), %eax
	movb	%al, (%edi,%ecx)
.Lc_ret:
	popl	%edi
	popl	%esi
	ret
	.size	na_copy_asm, .-na_copy_asm

/* t_u32 na_add8_asm(t_u32 *r, const t_u32 *a, const t_u32 *b) */
	.globl	na_add8_asm
	.type	na_add8_asm, @function
	.p2align 4
na_add8_asm:
	pushl	%esi
	pushl	%edi
	movl	12(%esp), %edi
	movl	16(%esp), %esi
	movl	20(%esp), %edx
	movl	(%esi), %eax
	addl	(%edx), %eax
	movl	%eax, (%edi)
	movl	4(%esi), %eax
	adcl	4(%edx), %eax
	movl	%eax, 4(%edi)
	movl	8(%esi), %eax
	adcl	8(%edx), %eax
	movl	%eax, 8(%edi)
	movl	12(%esi), %eax
	adcl	12(%edx), %eax
	movl	%eax, 12(%edi)
	movl	16(%esi), %eax
	adcl	16(%edx), %eax
	movl	%eax, 16(%edi)
	movl	20(%esi), %eax
	adcl	20(%edx), %eax
	movl	%eax, 20(%edi)
	movl	24(%esi), %eax
	adcl	24(%edx), %eax
	movl	%eax, 24(%edi)
	movl	28(%esi), %eax
	adcl	28(%edx), %eax
	movl	%eax, 28(%edi)
	sbbl	%eax, %eax
	negl	%eax
	popl	%edi
	popl	%esi
	ret
	.size	na_add8_asm, .-na_add8_asm

/* t_u32 na_addmul8_asm(t_u32 *r, const t_u32 *a, t_u32 m) */
	.globl	na_addmul8_asm
	.type	na_addmul8_asm, @function
	.p2align 4
na_addmul8_asm:
	pushl	%ebx
	pushl	%esi
	pushl	%edi
	pushl	%ebp
	movl	20(%esp), %edi
	movl	24(%esp), %esi
	movl	28(%esp), %ebp
	xorl	%ecx, %ecx
	movl	0(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 0(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	4(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 4(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	8(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 8(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	12(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 12(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	16(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 16(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	20(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 20(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	24(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 24(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	28(%esi), %eax
	mull	%ebp
	addl	%ecx, %eax
	adcl	$0, %edx
	addl	%eax, 28(%edi)
	adcl	$0, %edx
	movl	%edx, %ecx
	movl	%ecx, %eax
	popl	%ebp
	popl	%edi
	popl	%esi
	popl	%ebx
	ret
	.size	na_addmul8_asm, .-na_addmul8_asm

/* Scalar i386 SHA-256 block compression (GNU as, AT&T, cdecl).
 * void na_sha_asm(t_u32 *state, const t_u8 *block)
 *
 * Frame after four pushes and subl $544:
 *   0..255(%esp)    raw schedule W[0..63]
 *   256..511(%esp)  WK[0..63] = W[t] + K[t] (what the rounds read)
 *   512..535(%esp)  six stack slots for b, c, d, f, g, h
 *   564(%esp)       state, 568(%esp) block
 *
 * Working variables: e in %ebp, a in %esi. The other six live in the stack
 * slots and are renamed per round by NA_SHA_ROUND: round t's new a (old h's
 * successor) overwrites the old h slot, and its new e (old d + T1) overwrites
 * the old d slot, so the slot tuple (b,c,d,f,g,h) rotates right by one each
 * round: (B,C,D,F,G,H) -> (H,B,C,D,F,G). %ebx carries b^c into the next round
 * (new b^c = old a^b). Scratch: %eax, %ecx, %edx, %edi.
 */

	.text

/* NA_SHA_ROUND b, c, d, f, g, h, t: one SHA-256 round. e is %ebp, a is %esi,
 * b,c,d,f,g,h are %esp offsets, WK[t] is at 256+4*t(%esp), %ebx holds b^c on
 * entry and a^b (next round's b^c) on exit. */
	.macro	NA_SHA_ROUND b, c, d, f, g, h, t
	/* %ecx = WK[t] + h (off the critical path); %edi = f^g for Ch */
	movl	256+4*\t(%esp), %ecx
	movl	\f(%esp), %edi
	addl	\h(%esp), %ecx
	/* Sigma1(e) from two copies: %eax = ror6(e), %edx = ror11(e) -> ror25(e) */
	movl	%ebp, %eax
	xorl	\g(%esp), %edi		/* f^g */
	rorl	$6, %eax
	andl	%ebp, %edi		/* (f^g)&e */
	movl	%ebp, %edx
	rorl	$11, %edx
	xorl	\g(%esp), %edi		/* edi = Ch(e,f,g) */
	xorl	%edx, %eax		/* ror6(e)^ror11(e) */
	rorl	$14, %edx		/* ror25(e) */
	addl	%edi, %ecx		/* Ch + h + WK[t] */
	xorl	%edx, %eax		/* eax = Sigma1(e) */
	addl	%eax, %ecx		/* ecx = T1 */
	/* ebx = Maj(a,b,c) = ((a^b)&(b^c))^b; edi = a^b = next round's b^c */
	movl	%esi, %edi
	xorl	\b(%esp), %edi
	andl	%edi, %ebx
	xorl	\b(%esp), %ebx
	/* Sigma0(a) from two copies: %eax = ror2(a), %edx = ror13(a) -> ror22(a) */
	movl	%esi, %eax
	rorl	$2, %eax
	movl	%esi, %edx
	rorl	$13, %edx
	xorl	%edx, %eax
	rorl	$9, %edx		/* ror22(a) */
	xorl	%edx, %eax		/* eax = Sigma0(a) */
	addl	%ebx, %eax		/* eax = Sigma0 + Maj = T2 */
	movl	%edi, %ebx		/* ebx = a^b = next round's b^c */
	addl	%ecx, %eax		/* eax = T1 + T2 = new a */
	addl	\d(%esp), %ecx		/* ecx = T1 + d = new e */
	/* write back with slot renaming: old h slot <- old a, old d slot <- old e */
	movl	%esi, \h(%esp)
	movl	%ebp, \d(%esp)
	movl	%eax, %esi
	movl	%ecx, %ebp
	.endm

	.globl	na_sha_asm
	.type	na_sha_asm, @function
	.p2align 4
na_sha_asm:
	pushl	%ebx
	pushl	%esi
	pushl	%edi
	pushl	%ebp
	subl	$544, %esp
	/* load 16 big-endian words: raw into W[] and W+K into WK[] */
	movl	$na_sha_k256_scalar, %ebp
	movl	568(%esp), %esi
	xorl	%ecx, %ecx
.Ls_load:
	movl	(%esi,%ecx,4), %eax
	bswap	%eax
	movl	%eax, (%esp,%ecx,4)
	movl	(%ebp,%ecx,4), %edx
	addl	%eax, %edx
	movl	%edx, 256(%esp,%ecx,4)
	incl	%ecx
	cmpl	$16, %ecx
	jb	.Ls_load
	/* W[t] = s1(W[t-2]) + W[t-7] + s0(W[t-15]) + W[t-16], WK[t] = W[t] + K[t] */
.Ls_sched:
	movl	-8(%esp,%ecx,4), %eax
	movl	%eax, %edx
	movl	%eax, %ebx
	rorl	$17, %eax
	rorl	$19, %edx
	shrl	$10, %ebx
	xorl	%edx, %eax
	xorl	%ebx, %eax
	movl	-60(%esp,%ecx,4), %edx
	movl	%edx, %ebx
	movl	%edx, %edi
	rorl	$7, %edx
	rorl	$18, %ebx
	shrl	$3, %edi
	xorl	%ebx, %edx
	xorl	%edi, %edx
	addl	%edx, %eax
	addl	-28(%esp,%ecx,4), %eax
	addl	-64(%esp,%ecx,4), %eax
	movl	%eax, (%esp,%ecx,4)
	movl	(%ebp,%ecx,4), %edx
	addl	%eax, %edx
	movl	%edx, 256(%esp,%ecx,4)
	incl	%ecx
	cmpl	$64, %ecx
	jb	.Ls_sched
	/* working variables: e -> %ebp, a -> %esi, b,c,d,f,g,h -> 512..532 */
	movl	564(%esp), %edi
	movl	4(%edi), %ebx
	xorl	8(%edi), %ebx		/* %ebx = b^c */
	movl	4(%edi), %ecx
	movl	%ecx, 512(%esp)
	movl	8(%edi), %ecx
	movl	%ecx, 516(%esp)
	movl	12(%edi), %ecx
	movl	%ecx, 520(%esp)
	movl	20(%edi), %ecx
	movl	%ecx, 524(%esp)
	movl	24(%edi), %ecx
	movl	%ecx, 528(%esp)
	movl	28(%edi), %ecx
	movl	%ecx, 532(%esp)
	movl	0(%edi), %esi
	movl	16(%edi), %ebp
	/* 64 rounds, slot tuple (b,c,d,f,g,h) rotates right by one per round */
	NA_SHA_ROUND 512,516,520,524,528,532, 0
	NA_SHA_ROUND 532,512,516,520,524,528, 1
	NA_SHA_ROUND 528,532,512,516,520,524, 2
	NA_SHA_ROUND 524,528,532,512,516,520, 3
	NA_SHA_ROUND 520,524,528,532,512,516, 4
	NA_SHA_ROUND 516,520,524,528,532,512, 5
	NA_SHA_ROUND 512,516,520,524,528,532, 6
	NA_SHA_ROUND 532,512,516,520,524,528, 7
	NA_SHA_ROUND 528,532,512,516,520,524, 8
	NA_SHA_ROUND 524,528,532,512,516,520, 9
	NA_SHA_ROUND 520,524,528,532,512,516, 10
	NA_SHA_ROUND 516,520,524,528,532,512, 11
	NA_SHA_ROUND 512,516,520,524,528,532, 12
	NA_SHA_ROUND 532,512,516,520,524,528, 13
	NA_SHA_ROUND 528,532,512,516,520,524, 14
	NA_SHA_ROUND 524,528,532,512,516,520, 15
	NA_SHA_ROUND 520,524,528,532,512,516, 16
	NA_SHA_ROUND 516,520,524,528,532,512, 17
	NA_SHA_ROUND 512,516,520,524,528,532, 18
	NA_SHA_ROUND 532,512,516,520,524,528, 19
	NA_SHA_ROUND 528,532,512,516,520,524, 20
	NA_SHA_ROUND 524,528,532,512,516,520, 21
	NA_SHA_ROUND 520,524,528,532,512,516, 22
	NA_SHA_ROUND 516,520,524,528,532,512, 23
	NA_SHA_ROUND 512,516,520,524,528,532, 24
	NA_SHA_ROUND 532,512,516,520,524,528, 25
	NA_SHA_ROUND 528,532,512,516,520,524, 26
	NA_SHA_ROUND 524,528,532,512,516,520, 27
	NA_SHA_ROUND 520,524,528,532,512,516, 28
	NA_SHA_ROUND 516,520,524,528,532,512, 29
	NA_SHA_ROUND 512,516,520,524,528,532, 30
	NA_SHA_ROUND 532,512,516,520,524,528, 31
	NA_SHA_ROUND 528,532,512,516,520,524, 32
	NA_SHA_ROUND 524,528,532,512,516,520, 33
	NA_SHA_ROUND 520,524,528,532,512,516, 34
	NA_SHA_ROUND 516,520,524,528,532,512, 35
	NA_SHA_ROUND 512,516,520,524,528,532, 36
	NA_SHA_ROUND 532,512,516,520,524,528, 37
	NA_SHA_ROUND 528,532,512,516,520,524, 38
	NA_SHA_ROUND 524,528,532,512,516,520, 39
	NA_SHA_ROUND 520,524,528,532,512,516, 40
	NA_SHA_ROUND 516,520,524,528,532,512, 41
	NA_SHA_ROUND 512,516,520,524,528,532, 42
	NA_SHA_ROUND 532,512,516,520,524,528, 43
	NA_SHA_ROUND 528,532,512,516,520,524, 44
	NA_SHA_ROUND 524,528,532,512,516,520, 45
	NA_SHA_ROUND 520,524,528,532,512,516, 46
	NA_SHA_ROUND 516,520,524,528,532,512, 47
	NA_SHA_ROUND 512,516,520,524,528,532, 48
	NA_SHA_ROUND 532,512,516,520,524,528, 49
	NA_SHA_ROUND 528,532,512,516,520,524, 50
	NA_SHA_ROUND 524,528,532,512,516,520, 51
	NA_SHA_ROUND 520,524,528,532,512,516, 52
	NA_SHA_ROUND 516,520,524,528,532,512, 53
	NA_SHA_ROUND 512,516,520,524,528,532, 54
	NA_SHA_ROUND 532,512,516,520,524,528, 55
	NA_SHA_ROUND 528,532,512,516,520,524, 56
	NA_SHA_ROUND 524,528,532,512,516,520, 57
	NA_SHA_ROUND 520,524,528,532,512,516, 58
	NA_SHA_ROUND 516,520,524,528,532,512, 59
	NA_SHA_ROUND 512,516,520,524,528,532, 60
	NA_SHA_ROUND 532,512,516,520,524,528, 61
	NA_SHA_ROUND 528,532,512,516,520,524, 62
	NA_SHA_ROUND 524,528,532,512,516,520, 63
	/* 64 rounds done: tuple is rotated by 64 mod 6 = 4:
	 * b=520, c=524, d=528, f=532, g=512, h=516, a=%esi, e=%ebp */
	movl	564(%esp), %edi
	addl	%esi, 0(%edi)
	movl	520(%esp), %eax
	addl	%eax, 4(%edi)
	movl	524(%esp), %eax
	addl	%eax, 8(%edi)
	movl	528(%esp), %eax
	addl	%eax, 12(%edi)
	addl	%ebp, 16(%edi)
	movl	532(%esp), %eax
	addl	%eax, 20(%edi)
	movl	512(%esp), %eax
	addl	%eax, 24(%edi)
	movl	516(%esp), %eax
	addl	%eax, 28(%edi)
	addl	$544, %esp
	popl	%ebp
	popl	%edi
	popl	%esi
	popl	%ebx
	ret
	.size	na_sha_asm, .-na_sha_asm

	.section .rodata
	.p2align 6
na_sha_k256_scalar:
	.long	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5
	.long	0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5
	.long	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3
	.long	0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174
	.long	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc
	.long	0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da
	.long	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7
	.long	0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967
	.long	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13
	.long	0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85
	.long	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3
	.long	0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070
	.long	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5
	.long	0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3
	.long	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208
	.long	0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2
	.text

	.text
	.globl	na_sha_ni
	.type	na_sha_ni, @function
	.p2align 4
/* void na_sha_ni(t_u32 *state (8(%ebp)), const t_u8 *block (12(%ebp)))
 * The x86_64 SHA-NI compression ported to i386 cdecl. xmm0 is the message
 * (implicit operand of sha256rnds2), xmm1 ABEF, xmm2 CDGH, xmm3-xmm6 the
 * message schedule, xmm7 scratch. xmm8/xmm9/xmm10 have no i386 equivalent:
 * the byte-flip mask is a memory operand of pshufb, and the saved ABEF/CDGH
 * sit at 0(%esp)/16(%esp) of a 16-byte-aligned frame. %eax holds the round
 * constants, %ecx the block pointer, %edx the state pointer (all
 * caller-saved); %ebp is the only callee-saved register used. Every load and
 * store of the state and the block is a movdqu. */
na_sha_ni:
	pushl	%ebp
	movl	%esp, %ebp
	andl	$-16, %esp
	subl	$32, %esp
	movl	8(%ebp), %edx
	movl	12(%ebp), %ecx
	movl	$na_sha_ni_k256, %eax
	movdqu	(%edx), %xmm1
	movdqu	16(%edx), %xmm2
	pshufd	$0xB1, %xmm1, %xmm1
	pshufd	$0x1B, %xmm2, %xmm2
	movdqa	%xmm1, %xmm7
	palignr	$8, %xmm2, %xmm1
	pblendw	$0xF0, %xmm7, %xmm2
	movdqa	%xmm1, (%esp)
	movdqa	%xmm2, 16(%esp)
	/* rounds 0-3 */
	movdqu	(%ecx), %xmm0
	pshufb	na_sha_ni_flip, %xmm0
	movdqa	%xmm0, %xmm3
	paddd	(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 4-7 */
	movdqu	16(%ecx), %xmm0
	pshufb	na_sha_ni_flip, %xmm0
	movdqa	%xmm0, %xmm4
	paddd	16(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm4, %xmm3
	/* rounds 8-11 */
	movdqu	32(%ecx), %xmm0
	pshufb	na_sha_ni_flip, %xmm0
	movdqa	%xmm0, %xmm5
	paddd	32(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm5, %xmm4
	/* rounds 12-15 */
	movdqu	48(%ecx), %xmm0
	pshufb	na_sha_ni_flip, %xmm0
	movdqa	%xmm0, %xmm6
	paddd	48(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm6, %xmm7
	palignr	$4, %xmm5, %xmm7
	paddd	%xmm7, %xmm3
	sha256msg2	%xmm6, %xmm3
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm6, %xmm5
	/* rounds 16-19 */
	movdqa	%xmm3, %xmm0
	paddd	64(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm3, %xmm7
	palignr	$4, %xmm6, %xmm7
	paddd	%xmm7, %xmm4
	sha256msg2	%xmm3, %xmm4
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm3, %xmm6
	/* rounds 20-23 */
	movdqa	%xmm4, %xmm0
	paddd	80(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm4, %xmm7
	palignr	$4, %xmm3, %xmm7
	paddd	%xmm7, %xmm5
	sha256msg2	%xmm4, %xmm5
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm4, %xmm3
	/* rounds 24-27 */
	movdqa	%xmm5, %xmm0
	paddd	96(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm5, %xmm7
	palignr	$4, %xmm4, %xmm7
	paddd	%xmm7, %xmm6
	sha256msg2	%xmm5, %xmm6
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm5, %xmm4
	/* rounds 28-31 */
	movdqa	%xmm6, %xmm0
	paddd	112(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm6, %xmm7
	palignr	$4, %xmm5, %xmm7
	paddd	%xmm7, %xmm3
	sha256msg2	%xmm6, %xmm3
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm6, %xmm5
	/* rounds 32-35 */
	movdqa	%xmm3, %xmm0
	paddd	128(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm3, %xmm7
	palignr	$4, %xmm6, %xmm7
	paddd	%xmm7, %xmm4
	sha256msg2	%xmm3, %xmm4
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm3, %xmm6
	/* rounds 36-39 */
	movdqa	%xmm4, %xmm0
	paddd	144(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm4, %xmm7
	palignr	$4, %xmm3, %xmm7
	paddd	%xmm7, %xmm5
	sha256msg2	%xmm4, %xmm5
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm4, %xmm3
	/* rounds 40-43 */
	movdqa	%xmm5, %xmm0
	paddd	160(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm5, %xmm7
	palignr	$4, %xmm4, %xmm7
	paddd	%xmm7, %xmm6
	sha256msg2	%xmm5, %xmm6
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm5, %xmm4
	/* rounds 44-47 */
	movdqa	%xmm6, %xmm0
	paddd	176(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm6, %xmm7
	palignr	$4, %xmm5, %xmm7
	paddd	%xmm7, %xmm3
	sha256msg2	%xmm6, %xmm3
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm6, %xmm5
	/* rounds 48-51 */
	movdqa	%xmm3, %xmm0
	paddd	192(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm3, %xmm7
	palignr	$4, %xmm6, %xmm7
	paddd	%xmm7, %xmm4
	sha256msg2	%xmm3, %xmm4
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm3, %xmm6
	/* rounds 52-55 */
	movdqa	%xmm4, %xmm0
	paddd	208(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm4, %xmm7
	palignr	$4, %xmm3, %xmm7
	paddd	%xmm7, %xmm5
	sha256msg2	%xmm4, %xmm5
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 56-59 */
	movdqa	%xmm5, %xmm0
	paddd	224(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm5, %xmm7
	palignr	$4, %xmm4, %xmm7
	paddd	%xmm7, %xmm6
	sha256msg2	%xmm5, %xmm6
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 60-63 */
	movdqa	%xmm6, %xmm0
	paddd	240(%eax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	paddd	(%esp), %xmm1
	paddd	16(%esp), %xmm2
	pshufd	$0x1B, %xmm1, %xmm1
	pshufd	$0xB1, %xmm2, %xmm2
	movdqa	%xmm1, %xmm7
	pblendw	$0xF0, %xmm2, %xmm1
	palignr	$8, %xmm7, %xmm2
	movdqu	%xmm1, (%edx)
	movdqu	%xmm2, 16(%edx)
	movl	%ebp, %esp
	popl	%ebp
	ret
	.size	na_sha_ni, .-na_sha_ni

	.section .rodata
	.p2align 6
na_sha_ni_flip:
	.octa	0x0c0d0e0f08090a0b0405060700010203
na_sha_ni_k256:
	.long	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5
	.long	0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5
	.long	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3
	.long	0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174
	.long	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc
	.long	0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da
	.long	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7
	.long	0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967
	.long	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13
	.long	0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85
	.long	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3
	.long	0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070
	.long	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5
	.long	0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3
	.long	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208
	.long	0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2
	.text

/* t_u32 na_aperf_lo(void): the low word of APERF, the core's actual clock
 * cycles in C0, read with rdpru (ECX = 1; AMD Zen 2 and later, user mode).
 * The driver's cycle unit (CP 8.21f): unlike a TSC probe, it does not drift
 * when the SMT sibling is busy. */
	.text
	.globl	na_aperf_lo
	.type	na_aperf_lo, @function
na_aperf_lo:
	movl	$1, %ecx
	lfence
	rdpru
	lfence
	ret
	.size	na_aperf_lo, .-na_aperf_lo

	.section .note.GNU-stack,"",@progbits
