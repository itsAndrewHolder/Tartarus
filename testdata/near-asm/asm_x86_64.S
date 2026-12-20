/* (b) Hand-written x86_64 assembly (System V ABI) for the CP 8.21f
 * near-assembly experiment. Test data only: never shipped, never linked
 * into a slice (the card's "Do not").
 *
 * copy:    0-15 B overlapping GPR moves, 16-64 B overlapping SSE2 moves,
 *          129-256 B sixteen overlapping SSE2 moves (eight from each end),
 *          65-128 and 257-2047 B a 32-byte SSE2 loop plus an overlapping
 *          tail, from 2048 B rep movsb (ERMS/FSRM on the bench host).
 *          (Eight overlapping moves for 65-128 B ran copy104 at 38 cycles
 *          against 14 for the loop, so that range keeps the loop.)
 * add8:    the 8 32-bit limbs as 4 64-bit words, one add/adc chain.
 * addmul8: 4 64x32 mulq with add/adc carry propagation.
 * sha:     scalar x86-64 rounds (na_sha_asm): a..h in r8d-r15d renamed
 *          per round, K as immediates, nested-rotate Sigmas, b^c carried
 *          for Maj, the schedule in a 16-word stack ring computed three
 *          rounds ahead inside the round macro; no BMI, SSE or SHA
 *          extensions, the lane's own instruction set.
 * na_sha_ni: the SHA extensions (sha256rnds2/msg1/msg2), an ISA kernel the
 *          lane's C cannot reach: four rounds per sha256rnds2 pair, the
 *          schedule by sha256msg1/msg2 and palignr.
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
	movl	%edi, %ecx
1:	decl	%ecx
	jnz	1b
	ret
	.size	na_spin, .-na_spin

/* void na_copy_asm(t_u8 *dst (rdi), const t_u8 *src (rsi), t_u32 n (edx)) */
	.globl	na_copy_asm
	.type	na_copy_asm, @function
	.p2align 4
na_copy_asm:
	movl	%edx, %ecx
	cmpq	$16, %rcx
	jb	.Lc_lt16
	cmpq	$32, %rcx
	ja	.Lc_gt32
	movdqu	(%rsi), %xmm0
	movdqu	-16(%rsi,%rcx), %xmm1
	movdqu	%xmm0, (%rdi)
	movdqu	%xmm1, -16(%rdi,%rcx)
	ret
.Lc_gt32:
	cmpq	$64, %rcx
	ja	.Lc_gt64
	movdqu	(%rsi), %xmm0
	movdqu	16(%rsi), %xmm1
	movdqu	-32(%rsi,%rcx), %xmm2
	movdqu	-16(%rsi,%rcx), %xmm3
	movdqu	%xmm0, (%rdi)
	movdqu	%xmm1, 16(%rdi)
	movdqu	%xmm2, -32(%rdi,%rcx)
	movdqu	%xmm3, -16(%rdi,%rcx)
	ret
.Lc_gt64:
	cmpq	$128, %rcx
	jbe	.Lc_mid
	cmpq	$256, %rcx
	ja	.Lc_gt256
	movdqu	0(%rsi), %xmm0
	movdqu	16(%rsi), %xmm1
	movdqu	32(%rsi), %xmm2
	movdqu	48(%rsi), %xmm3
	movdqu	64(%rsi), %xmm4
	movdqu	80(%rsi), %xmm5
	movdqu	96(%rsi), %xmm6
	movdqu	112(%rsi), %xmm7
	movdqu	-128(%rsi,%rcx), %xmm8
	movdqu	-112(%rsi,%rcx), %xmm9
	movdqu	-96(%rsi,%rcx), %xmm10
	movdqu	-80(%rsi,%rcx), %xmm11
	movdqu	-64(%rsi,%rcx), %xmm12
	movdqu	-48(%rsi,%rcx), %xmm13
	movdqu	-32(%rsi,%rcx), %xmm14
	movdqu	-16(%rsi,%rcx), %xmm15
	movdqu	%xmm0, 0(%rdi)
	movdqu	%xmm1, 16(%rdi)
	movdqu	%xmm2, 32(%rdi)
	movdqu	%xmm3, 48(%rdi)
	movdqu	%xmm4, 64(%rdi)
	movdqu	%xmm5, 80(%rdi)
	movdqu	%xmm6, 96(%rdi)
	movdqu	%xmm7, 112(%rdi)
	movdqu	%xmm8, -128(%rdi,%rcx)
	movdqu	%xmm9, -112(%rdi,%rcx)
	movdqu	%xmm10, -96(%rdi,%rcx)
	movdqu	%xmm11, -80(%rdi,%rcx)
	movdqu	%xmm12, -64(%rdi,%rcx)
	movdqu	%xmm13, -48(%rdi,%rcx)
	movdqu	%xmm14, -32(%rdi,%rcx)
	movdqu	%xmm15, -16(%rdi,%rcx)
	ret
.Lc_gt256:
	cmpq	$2048, %rcx
	jae	.Lc_rep
.Lc_mid:
	movdqu	-32(%rsi,%rcx), %xmm2
	movdqu	-16(%rsi,%rcx), %xmm3
	leaq	-32(%rdi,%rcx), %r8
	movq	%rcx, %rdx
	shrq	$5, %rdx
.Lc_loop:
	movdqu	(%rsi), %xmm0
	movdqu	16(%rsi), %xmm1
	movdqu	%xmm0, (%rdi)
	movdqu	%xmm1, 16(%rdi)
	addq	$32, %rsi
	addq	$32, %rdi
	decq	%rdx
	jnz	.Lc_loop
	movdqu	%xmm2, (%r8)
	movdqu	%xmm3, 16(%r8)
	ret
.Lc_rep:
	rep movsb
	ret
.Lc_lt16:
	cmpl	$8, %ecx
	jb	.Lc_lt8
	movq	(%rsi), %rax
	movq	-8(%rsi,%rcx), %rdx
	movq	%rax, (%rdi)
	movq	%rdx, -8(%rdi,%rcx)
	ret
.Lc_lt8:
	cmpl	$4, %ecx
	jb	.Lc_lt4
	movl	(%rsi), %eax
	movl	-4(%rsi,%rcx), %edx
	movl	%eax, (%rdi)
	movl	%edx, -4(%rdi,%rcx)
	ret
.Lc_lt4:
	testl	%ecx, %ecx
	jz	.Lc_ret
	movzbl	(%rsi), %eax
	movzbl	-1(%rsi,%rcx), %edx
	movq	%rcx, %r8
	shrq	$1, %r8
	movzbl	(%rsi,%r8), %r9d
	movb	%al, (%rdi)
	movb	%dl, -1(%rdi,%rcx)
	movb	%r9b, (%rdi,%r8)
.Lc_ret:
	ret
	.size	na_copy_asm, .-na_copy_asm

/* t_u32 na_add8_asm(t_u32 *r (rdi), const t_u32 *a (rsi), const t_u32 *b (rdx)) */
	.globl	na_add8_asm
	.type	na_add8_asm, @function
	.p2align 4
na_add8_asm:
	movq	(%rsi), %rax
	addq	(%rdx), %rax
	movq	%rax, (%rdi)
	movq	8(%rsi), %rax
	adcq	8(%rdx), %rax
	movq	%rax, 8(%rdi)
	movq	16(%rsi), %rax
	adcq	16(%rdx), %rax
	movq	%rax, 16(%rdi)
	movq	24(%rsi), %rax
	adcq	24(%rdx), %rax
	movq	%rax, 24(%rdi)
	setc	%al
	movzbl	%al, %eax
	ret
	.size	na_add8_asm, .-na_add8_asm

/* t_u32 na_addmul8_asm(t_u32 *r (rdi), const t_u32 *a (rsi), t_u32 m (edx)) */
	.globl	na_addmul8_asm
	.type	na_addmul8_asm, @function
	.p2align 4
na_addmul8_asm:
	movl	%edx, %ecx
	xorl	%r8d, %r8d
	movq	0(%rsi), %rax
	mulq	%rcx
	addq	%r8, %rax
	adcq	$0, %rdx
	addq	%rax, 0(%rdi)
	adcq	$0, %rdx
	movq	%rdx, %r8
	movq	8(%rsi), %rax
	mulq	%rcx
	addq	%r8, %rax
	adcq	$0, %rdx
	addq	%rax, 8(%rdi)
	adcq	$0, %rdx
	movq	%rdx, %r8
	movq	16(%rsi), %rax
	mulq	%rcx
	addq	%r8, %rax
	adcq	$0, %rdx
	addq	%rax, 16(%rdi)
	adcq	$0, %rdx
	movq	%rdx, %r8
	movq	24(%rsi), %rax
	mulq	%rcx
	addq	%r8, %rax
	adcq	$0, %rdx
	addq	%rax, 24(%rdi)
	adcq	$0, %rdx
	movq	%rdx, %r8
	movl	%r8d, %eax
	ret
	.size	na_addmul8_asm, .-na_addmul8_asm

/* Scalar SHA-256 block compression for x86-64 (System V ABI), baseline
 * integer instructions only (no rorx/andn/BMI, no SSE/AVX, no SHA-NI).
 *
 *   void na_sha_asm(t_u32 *state (rdi), const t_u8 *block (rsi))
 *
 * a..h live in r8d..r15d (roles renamed per round by the macro arguments, no
 * moves between rounds; 64 rounds is a whole number of rotations). The 16-word
 * schedule ring sits at 0..60(%rsp), W[0..15] loaded big-endian from the block
 * and W[16..63] computed in place by SHA2_RS, three rounds ahead of use and
 * interleaved with the round so the two independent chains overlap. K[t] is an
 * immediate, so no constant table and no %rbp base. %edi carries b^c from the
 * previous round for Maj. Callee-saved rbx, rbp, r12-r15 are preserved. */
	.text

/* SHA2_R a, b, c, d, e, f, g, h, k, w: one SHA-256 round, no schedule update.
 *   T1 = h + Sigma1(e) + Ch(e,f,g) + K[t] + W[t]; d += T1; h = T1 + Sigma0(a)
 *   + Maj(a,b,c)
 * Sigma1(e) = ror6(ror5(ror14(e)^e)^e), Sigma0(a) = ror2(ror11(ror9(a)^a)^a),
 * Ch = ((f^g)&e)^g, Maj = ((a^b)&(b^c))^b. Scratch: %eax, %ebx, %ecx, %esi;
 * %edi enters holding b^c and leaves holding a^b; %edx, %ebp untouched. */
	.macro	SHA2_R a, b, c, d, e, f, g, h, k, w
	/* Ch(e,f,g) = ((f^g)&e)^g -> %ecx */
	movl	\f, %ecx
	xorl	\g, %ecx
	andl	\e, %ecx
	xorl	\g, %ecx
	/* Sigma1(e) = ror6(ror5(ror14(e)^e)^e) -> %eax */
	movl	\e, %eax
	rorl	$14, %eax
	xorl	\e, %eax
	rorl	$5, %eax
	xorl	\e, %eax
	rorl	$6, %eax
	/* h + K[t] + W[t] -> %ebx */
	movl	\h, %ebx
	addl	$\k, %ebx
	addl	\w(%rsp), %ebx
	/* T1 = Sigma1 + Ch + (h+K+W) -> %ebx */
	addl	%eax, %ebx
	addl	%ecx, %ebx
	/* d += T1 */
	addl	%ebx, \d
	/* Sigma0(a) = ror2(ror11(ror9(a)^a)^a) -> %ecx */
	movl	\a, %ecx
	rorl	$9, %ecx
	xorl	\a, %ecx
	rorl	$11, %ecx
	xorl	\a, %ecx
	rorl	$2, %ecx
	/* Maj(a,b,c) = ((a^b)&(b^c))^b -> %edi; a^b -> %esi */
	movl	\a, %esi
	xorl	\b, %esi
	andl	%esi, %edi
	xorl	\b, %edi
	/* h = T1 + Sigma0 + Maj */
	addl	%ecx, %ebx
	addl	%edi, %ebx
	movl	%ebx, \h
	movl	%esi, %edi
	.endm

/* SHA2_RS a, b, c, d, e, f, g, h, k, w, s2, s7, s15, s0: one SHA-256 round
 * interleaved with the schedule word W[n] (n = t+3):
 *   W[n] = sigma1(W[n-2]) + W[n-7] + sigma0(W[n-15]) + W[n-16],
 *   sigma1(x) = ror17(ror2(x)^x) ^ (x>>10),
 *   sigma0(x) = ror7(ror11(x)^x) ^ (x>>3).
 * s2, s7, s15 are the ring byte offsets of W[n-2], W[n-7], W[n-15]; s0 is
 * both the offset of W[n-16] and the slot W[n] overwrites. w is the offset of
 * W[t]. Scratch adds %edx, %ebp. */
	.macro	SHA2_RS a, b, c, d, e, f, g, h, k, w, s2, s7, s15, s0
	/* Ch(e,f,g) = ((f^g)&e)^g -> %ecx */
	movl	\f, %ecx
	xorl	\g, %ecx
	andl	\e, %ecx
	xorl	\g, %ecx
	/* Sigma1(e) = ror6(ror5(ror14(e)^e)^e) -> %eax */
	movl	\e, %eax
	rorl	$14, %eax
	xorl	\e, %eax
	rorl	$5, %eax
	xorl	\e, %eax
	rorl	$6, %eax
	/* sigma1(W[n-2]) = ror17(ror2(x)^x) ^ (x>>10) -> %ebp */
	movl	\s2(%rsp), %edx
	movl	%edx, %ebp
	rorl	$2, %ebp
	xorl	%edx, %ebp
	rorl	$17, %ebp
	shrl	$10, %edx
	xorl	%edx, %ebp
	/* h + K[t] + W[t] -> %ebx */
	movl	\h, %ebx
	addl	$\k, %ebx
	addl	\w(%rsp), %ebx
	/* T1 = Sigma1 + Ch + (h+K+W) -> %ebx */
	addl	%eax, %ebx
	addl	%ecx, %ebx
	/* d += T1 */
	addl	%ebx, \d
	/* sigma0(W[n-15]) = ror7(ror11(y)^y) ^ (y>>3) -> %eax */
	movl	\s15(%rsp), %edx
	movl	%edx, %eax
	rorl	$11, %eax
	xorl	%edx, %eax
	rorl	$7, %eax
	shrl	$3, %edx
	xorl	%edx, %eax
	/* W[n] = sigma1 + sigma0 + W[n-7] + W[n-16] -> slot s0 */
	addl	%eax, %ebp
	addl	\s7(%rsp), %ebp
	addl	\s0(%rsp), %ebp
	movl	%ebp, \s0(%rsp)
	/* Sigma0(a) = ror2(ror11(ror9(a)^a)^a) -> %ecx */
	movl	\a, %ecx
	rorl	$9, %ecx
	xorl	\a, %ecx
	rorl	$11, %ecx
	xorl	\a, %ecx
	rorl	$2, %ecx
	/* Maj(a,b,c) = ((a^b)&(b^c))^b -> %edi; a^b -> %esi */
	movl	\a, %esi
	xorl	\b, %esi
	andl	%esi, %edi
	xorl	\b, %edi
	/* h = T1 + Sigma0 + Maj */
	addl	%ecx, %ebx
	addl	%edi, %ebx
	movl	%ebx, \h
	movl	%esi, %edi
	.endm

	.globl	na_sha_asm
	.type	na_sha_asm, @function
	.p2align 4
na_sha_asm:
	pushq	%rbx
	pushq	%rbp
	pushq	%r12
	pushq	%r13
	pushq	%r14
	pushq	%r15
	subq	$72, %rsp
	movq	%rdi, 64(%rsp)
	/* a..h = state[0..7] in r8d..r15d */
	movl	0(%rdi), %r8d
	movl	4(%rdi), %r9d
	movl	8(%rdi), %r10d
	movl	12(%rdi), %r11d
	movl	16(%rdi), %r12d
	movl	20(%rdi), %r13d
	movl	24(%rdi), %r14d
	movl	28(%rdi), %r15d
	/* W[0..15] = the block, big-endian, in the ring at 0..60(%rsp) */
	movl	0(%rsi), %eax
	movl	4(%rsi), %ebx
	movl	8(%rsi), %ecx
	movl	12(%rsi), %edx
	bswap	%eax
	bswap	%ebx
	bswap	%ecx
	bswap	%edx
	movl	%eax, 0(%rsp)
	movl	%ebx, 4(%rsp)
	movl	%ecx, 8(%rsp)
	movl	%edx, 12(%rsp)
	movl	16(%rsi), %eax
	movl	20(%rsi), %ebx
	movl	24(%rsi), %ecx
	movl	28(%rsi), %edx
	bswap	%eax
	bswap	%ebx
	bswap	%ecx
	bswap	%edx
	movl	%eax, 16(%rsp)
	movl	%ebx, 20(%rsp)
	movl	%ecx, 24(%rsp)
	movl	%edx, 28(%rsp)
	movl	32(%rsi), %eax
	movl	36(%rsi), %ebx
	movl	40(%rsi), %ecx
	movl	44(%rsi), %edx
	bswap	%eax
	bswap	%ebx
	bswap	%ecx
	bswap	%edx
	movl	%eax, 32(%rsp)
	movl	%ebx, 36(%rsp)
	movl	%ecx, 40(%rsp)
	movl	%edx, 44(%rsp)
	movl	48(%rsi), %eax
	movl	52(%rsi), %ebx
	movl	56(%rsi), %ecx
	movl	60(%rsi), %edx
	bswap	%eax
	bswap	%ebx
	bswap	%ecx
	bswap	%edx
	movl	%eax, 48(%rsp)
	movl	%ebx, 52(%rsp)
	movl	%ecx, 56(%rsp)
	movl	%edx, 60(%rsp)
	/* the first Maj needs b^c in %edi */
	movl	%r9d, %edi
	xorl	%r10d, %edi
	/* rounds 0-7: W[0..7] loaded */
	SHA2_R	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0x428a2f98, 0
	SHA2_R	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0x71374491, 4
	SHA2_R	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0xb5c0fbcf, 8
	SHA2_R	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0xe9b5dba5, 12
	SHA2_R	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x3956c25b, 16
	SHA2_R	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0x59f111f1, 20
	SHA2_R	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x923f82a4, 24
	SHA2_R	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0xab1c5ed5, 28
	/* rounds 8-12: W[8..12] loaded */
	SHA2_R	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0xd807aa98, 32
	SHA2_R	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0x12835b01, 36
	SHA2_R	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0x243185be, 40
	SHA2_R	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0x550c7dc3, 44
	SHA2_R	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x72be5d74, 48
	/* rounds 13-15: schedule W[16..18] three ahead of use */
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0x80deb1fe, 52, 56, 36, 4, 0
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x9bdc06a7, 56, 60, 40, 8, 4
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0xc19bf174, 60, 0, 44, 12, 8
	/* rounds 16-23: schedule W[19..26] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0xe49b69c1, 0, 4, 48, 16, 12
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0xefbe4786, 4, 8, 52, 20, 16
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0x0fc19dc6, 8, 12, 56, 24, 20
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0x240ca1cc, 12, 16, 60, 28, 24
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x2de92c6f, 16, 20, 0, 32, 28
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0x4a7484aa, 20, 24, 4, 36, 32
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x5cb0a9dc, 24, 28, 8, 40, 36
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0x76f988da, 28, 32, 12, 44, 40
	/* rounds 24-31: schedule W[27..34] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0x983e5152, 32, 36, 16, 48, 44
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0xa831c66d, 36, 40, 20, 52, 48
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0xb00327c8, 40, 44, 24, 56, 52
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0xbf597fc7, 44, 48, 28, 60, 56
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0xc6e00bf3, 48, 52, 32, 0, 60
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0xd5a79147, 52, 56, 36, 4, 0
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x06ca6351, 56, 60, 40, 8, 4
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0x14292967, 60, 0, 44, 12, 8
	/* rounds 32-39: schedule W[35..42] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0x27b70a85, 0, 4, 48, 16, 12
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0x2e1b2138, 4, 8, 52, 20, 16
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0x4d2c6dfc, 8, 12, 56, 24, 20
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0x53380d13, 12, 16, 60, 28, 24
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x650a7354, 16, 20, 0, 32, 28
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0x766a0abb, 20, 24, 4, 36, 32
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x81c2c92e, 24, 28, 8, 40, 36
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0x92722c85, 28, 32, 12, 44, 40
	/* rounds 40-47: schedule W[43..50] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0xa2bfe8a1, 32, 36, 16, 48, 44
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0xa81a664b, 36, 40, 20, 52, 48
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0xc24b8b70, 40, 44, 24, 56, 52
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0xc76c51a3, 44, 48, 28, 60, 56
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0xd192e819, 48, 52, 32, 0, 60
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0xd6990624, 52, 56, 36, 4, 0
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0xf40e3585, 56, 60, 40, 8, 4
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0x106aa070, 60, 0, 44, 12, 8
	/* rounds 48-55: schedule W[51..58] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0x19a4c116, 0, 4, 48, 16, 12
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0x1e376c08, 4, 8, 52, 20, 16
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0x2748774c, 8, 12, 56, 24, 20
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0x34b0bcb5, 12, 16, 60, 28, 24
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x391c0cb3, 16, 20, 0, 32, 28
	SHA2_RS	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0x4ed8aa4a, 20, 24, 4, 36, 32
	SHA2_RS	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0x5b9cca4f, 24, 28, 8, 40, 36
	SHA2_RS	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0x682e6ff3, 28, 32, 12, 44, 40
	/* rounds 56-60: schedule W[59..63] */
	SHA2_RS	%r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, 0x748f82ee, 32, 36, 16, 48, 44
	SHA2_RS	%r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, %r14d, 0x78a5636f, 36, 40, 20, 52, 48
	SHA2_RS	%r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, %r13d, 0x84c87814, 40, 44, 24, 56, 52
	SHA2_RS	%r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, %r12d, 0x8cc70208, 44, 48, 28, 60, 56
	SHA2_RS	%r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, %r11d, 0x90befffa, 48, 52, 32, 0, 60
	/* rounds 61-63: no more schedule words */
	SHA2_R	%r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, %r10d, 0xa4506ceb, 52
	SHA2_R	%r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, %r9d, 0xbef9a3f7, 56
	SHA2_R	%r9d, %r10d, %r11d, %r12d, %r13d, %r14d, %r15d, %r8d, 0xc67178f2, 60
	/* state[i] += a..h: 64 rounds is a whole number of role rotations */
	movq	64(%rsp), %rdi
	addl	%r8d, 0(%rdi)
	addl	%r9d, 4(%rdi)
	addl	%r10d, 8(%rdi)
	addl	%r11d, 12(%rdi)
	addl	%r12d, 16(%rdi)
	addl	%r13d, 20(%rdi)
	addl	%r14d, 24(%rdi)
	addl	%r15d, 28(%rdi)
	addq	$72, %rsp
	popq	%r15
	popq	%r14
	popq	%r13
	popq	%r12
	popq	%rbp
	popq	%rbx
	ret
	.size	na_sha_asm, .-na_sha_asm

/* void na_sha_ni(t_u32 *state (rdi), const t_u8 *block (rsi))
 * xmm0 message (implicit operand of sha256rnds2), xmm1 ABEF, xmm2 CDGH,
 * xmm3-xmm6 message schedule, xmm7 scratch, xmm8 byte-flip mask,
 * xmm9/xmm10 the saved state. */
	.globl	na_sha_ni
	.type	na_sha_ni, @function
	.p2align 4
na_sha_ni:
	leaq	na_sha_ni_k256(%rip), %rax
	movdqu	(%rdi), %xmm1
	movdqu	16(%rdi), %xmm2
	pshufd	$0xB1, %xmm1, %xmm1
	pshufd	$0x1B, %xmm2, %xmm2
	movdqa	%xmm1, %xmm7
	palignr	$8, %xmm2, %xmm1
	pblendw	$0xF0, %xmm7, %xmm2
	movdqa	na_sha_ni_flip(%rip), %xmm8
	movdqa	%xmm1, %xmm9
	movdqa	%xmm2, %xmm10
	/* rounds 0-3 */
	movdqu	0(%rsi), %xmm0
	pshufb	%xmm8, %xmm0
	movdqa	%xmm0, %xmm3
	paddd	0(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 4-7 */
	movdqu	16(%rsi), %xmm0
	pshufb	%xmm8, %xmm0
	movdqa	%xmm0, %xmm4
	paddd	16(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm4, %xmm3
	/* rounds 8-11 */
	movdqu	32(%rsi), %xmm0
	pshufb	%xmm8, %xmm0
	movdqa	%xmm0, %xmm5
	paddd	32(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	sha256msg1	%xmm5, %xmm4
	/* rounds 12-15 */
	movdqu	48(%rsi), %xmm0
	pshufb	%xmm8, %xmm0
	movdqa	%xmm0, %xmm6
	paddd	48(%rax), %xmm0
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
	paddd	64(%rax), %xmm0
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
	paddd	80(%rax), %xmm0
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
	paddd	96(%rax), %xmm0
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
	paddd	112(%rax), %xmm0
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
	paddd	128(%rax), %xmm0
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
	paddd	144(%rax), %xmm0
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
	paddd	160(%rax), %xmm0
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
	paddd	176(%rax), %xmm0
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
	paddd	192(%rax), %xmm0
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
	paddd	208(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm4, %xmm7
	palignr	$4, %xmm3, %xmm7
	paddd	%xmm7, %xmm5
	sha256msg2	%xmm4, %xmm5
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 56-59 */
	movdqa	%xmm5, %xmm0
	paddd	224(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	movdqa	%xmm5, %xmm7
	palignr	$4, %xmm4, %xmm7
	paddd	%xmm7, %xmm6
	sha256msg2	%xmm5, %xmm6
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	/* rounds 60-63 */
	movdqa	%xmm6, %xmm0
	paddd	240(%rax), %xmm0
	sha256rnds2	%xmm1, %xmm2
	pshufd	$0x0E, %xmm0, %xmm0
	sha256rnds2	%xmm2, %xmm1
	paddd	%xmm9, %xmm1
	paddd	%xmm10, %xmm2
	pshufd	$0x1B, %xmm1, %xmm1
	pshufd	$0xB1, %xmm2, %xmm2
	movdqa	%xmm1, %xmm7
	pblendw	$0xF0, %xmm2, %xmm1
	palignr	$8, %xmm7, %xmm2
	movdqu	%xmm1, (%rdi)
	movdqu	%xmm2, 16(%rdi)
	ret
	.size	na_sha_ni, .-na_sha_ni

	.section .rodata
	.p2align 4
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
