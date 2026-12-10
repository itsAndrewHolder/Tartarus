/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_U64_H
#define T_U64_H

#include "tartarus.h"

/*
 * Opaque unsigned 64-bit value (CP 6.4). Callers receive and pass it by
 * value and touch it only through the t_u64_* functions below: the fields
 * are private, not API. Arithmetic is modulo 2^64. Every operation is
 * @tartarus-hot: no out-of-line call on any lane, so no compiler 64-bit
 * helper either.
 *
 * Backends (CP 6.5): the lane registry picks one per lane. Lanes whose
 * Dir 1.1 profile records a 64-bit unsigned long (LP64) compile
 * t_u64_native.c, whose operations compile to native 64-bit instructions;
 * every other lane (16/32-bit DOS, SPARC, i386, Windows LLP64) compiles
 * t_u64_pair.c, which works on two 32-bit halves. Both share this handle
 * and give identical results (L5-cbmc proves both, L4-diff-exec compares
 * their traces).
 */
typedef struct t_u64_s {
    t_u32 lo;
    t_u32 hi;
} t_u64;

/* Return v widened to 64 bits (high half zero). */
t_u64 t_u64_from_u32(t_u32 v);

/* Return a + b modulo 2^64. */
t_u64 t_u64_add(t_u64 a, t_u64 b);

/* Return a - b modulo 2^64. */
t_u64 t_u64_sub(t_u64 a, t_u64 b);

/* Return the full 64-bit product of a and b (never truncated). */
t_u64 t_u64_mul_32x32(t_u32 a, t_u32 b);

/*
 * Return a shifted left by n bits, bits past bit 63 dropped. n must be in
 * 0..63: a larger n is a t_assert failure, and where an assert does not
 * stop execution the result is zero.
 */
t_u64 t_u64_shl(t_u64 a, t_u32 n);

/* Return a shifted right by n bits (zero fill); n as for t_u64_shl. */
t_u64 t_u64_shr(t_u64 a, t_u32 n);

/* Return -1, 0 or 1 as a is less than, equal to or greater than b. */
t_i32 t_u64_cmp(t_u64 a, t_u64 b);

/* Return T_TRUE when a equals b, else T_FALSE. */
t_bool t_u64_eq(t_u64 a, t_u64 b);

/*
 * Return n / d and store n % d at *rem (rem must point to a writable t_u32).
 * d == 0 is a t_assert failure; where an assert does not stop execution the
 * quotient and remainder are zero.
 */
t_u64 t_u64_divmod_u32(t_u64 n, t_u32 d, t_u32 *rem);

/* Return the low 32 bits of a. */
t_u32 t_u64_lo(t_u64 a);

/* Return the high 32 bits of a. */
t_u32 t_u64_hi(t_u64 a);

#endif /* T_U64_H */
