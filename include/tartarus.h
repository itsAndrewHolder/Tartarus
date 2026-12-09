#ifndef TARTARUS_H
#define TARTARUS_H

/*
 * Tartarus Audited C89 Runtime Contract Header
 *
 * Provides portable assertions, constant-time/volatile memory zeroing,
 * cross-architecture Differential Execution trace emitters, CBMC symbolic
 * nondeterminism hooks, audited modular 32-bit wrapping/rotation math, the
 * bit primitives, and the endian-exact wire primitives of tartarus_wire.h.
 */

#include <stddef.h>
#include <tartarus_types.h>
#include "tartarus_wire.h"

void t_assert(t_bool ok);
void t_hot_assert(t_bool ok);
/* Report an assertion failure at site and trap on the target. */
void t_assert_fail(t_u32 site);

/* Zero len bytes at ptr via volatile byte stores so the compiler cannot elide wiping. */
void t_secure_zero(void *ptr, size_t len);

/* Zero n_words whole t_u32 objects at p (so p is t_u32-aligned) via volatile word stores (CP 6.9). */
void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words);

/* Emit a deterministic 32-bit unsigned trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_u32(const char *tag, t_u32 val);

/* Emit a deterministic 32-bit signed trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_i32(const char *tag, t_i32 val);

/*
 * Emit the exact bit pattern of a double ("T_DIFF:<tag>=<16 hex digits>",
 * most significant first: 0.1 is 3fb999999999999a) for L4-diff-exec
 * (CP 6.10). Every NaN prints "nan" (Q35: NaN payloads differ by lane). D10:
 * scalar float results are bit-exact across lanes, so every GCC and Clang
 * lane builds with -ffp-contract=off (no fused multiply-add) and Open
 * Watcom never fuses (x87 has no fused operation). x87 extended-precision
 * lanes (DOS) hold intermediates in 80-bit registers: store each result in
 * a double object between operations so it is rounded to double before the
 * next one; the f64_bits_ok fixture traces a sum that a lane rounding twice
 * (to 64 bits, then to 53) gets wrong. Defined in include/tartarus_rt_f64.c,
 * which the DOS lanes link only when a slice calls this function (a double
 * in any Watcom object pulls in the x87 emulator).
 */
void t_emit_f64_bits(const char *tag, double v);

/* Return a symbolic 32-bit unsigned value under CBMC (L5-cbmc), or 0U natively. */
t_u32 t_nondet_u32(void);

/* Return a symbolic 8-bit unsigned value under CBMC (L5-cbmc), or 0U natively. */
t_u8 t_nondet_u8(void);

/* Return the JPL Rule 10 guarded 64-byte scratch buffer checked for canary integrity on DOS. */
t_u8 *t_canary_scratch(void);

/*
 * Mutex API (CP 5.12). t_mutex_t comes from the lane's generated
 * tartarus_types.h; the registry links the lane's sync backend
 * (tartarus_sync_pthreads.c or tartarus_sync_single.c).
 */
/* Initialize *m unlocked; returns 0, or non-zero if the backend refuses. */
int t_mutex_init(t_mutex_t *m);

/* Lock *m; the single-thread backend asserts it was unlocked. */
void t_mutex_lock(t_mutex_t *m);

/* Unlock *m; the single-thread backend asserts it was locked. */
void t_mutex_unlock(t_mutex_t *m);

/* Destroy an unlocked *m. */
void t_mutex_destroy(t_mutex_t *m);

/*
 * Runtime line printers (CP 3.5), defined in include/tartarus_rt_assert.c and
 * called by every lane runtime; output goes through t_rt_write
 * (include/tartarus_rt_asm.h).
 * t_rt_print_line writes "<head><name><sep><value>[: <tail>]\n" to fd from a
 * bounded stack buffer (512 bytes; head and name stop at byte 448 so value
 * and ": " always fit, the rest is truncated, the '\n' is kept), continuing
 * partial writes for at most 64 write calls. A negative value is printed as
 * its magnitude after a sep ending in '-'; a null tail prints no ": <tail>".
 */
void t_rt_print_line(int fd, const char *head, const char *name, const char *sep,
                     unsigned long value, const char *tail);

/* Encode the site as eight hexadecimal digits after marker, emit it, then trap. */
void t_rt_report_site(const char *marker, t_u32 site);

/*
 * Audited modular 32-bit wrapping arithmetic and bit-rotation primitives,
 * defined in core/t_rtmath/t_rtmath.c. "tartarus export --std c99" emits them
 * as static inline definitions for C99 and C++ consumers (CP 5.11).
 */
/* Compute (a + b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);

/* Compute (a - b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);

/* Compute (a * b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);

/* Rotate 32-bit unsigned word x left by (n & 31) bits. */
t_u32 t_rotl_u32(t_u32 x, t_u32 n);

/* Rotate 32-bit unsigned word x right by (n & 31) bits. */
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

/*
 * Bit primitives (CP 6.3), defined in core/t_rtmath/t_rtmath.c. The field
 * helpers need width in 1..32 and lsb + width <= 32: out of range is a
 * t_assert failure (a trap on every lane), and where an assert does not
 * stop execution the helper returns x unchanged. Each is @tartarus-hot (no
 * out-of-line call, checked by L4-asm-check) and CBMC-proven equal to a
 * bitwise loop reference (core/t_rtmath/formal_t_rtmath.c).
 */
/* Return bits lsb..lsb+width-1 of x, shifted down to bit 0. */
t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width);

/* Return x with bits lsb..lsb+width-1 replaced by the low width bits of v. */
t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v);

/* Count leading zero bits of x; t_clz_u32(0) is 32. */
t_u32 t_clz_u32(t_u32 x);

/* Count trailing zero bits of x; t_ctz_u32(0) is 32. */
t_u32 t_ctz_u32(t_u32 x);

/* Count the set bits of x. */
t_u32 t_popcnt_u32(t_u32 x);

/*
 * Non-aliasing check (CP 6.7), defined in core/t_rtmath/t_rtmath.c: T_TRUE
 * when [a_off, a_off + a_len) and [b_off, b_off + b_len), offsets within one
 * caller-known object, share no element (an empty range is disjoint from
 * every range); it never wraps. Start a function whose pointer parameters
 * carry @tartarus-restrict with t_assert(t_ranges_disjoint(...)); separate
 * objects are proven distinct in a CBMC harness instead (t_same_object).
 */
t_bool t_ranges_disjoint(t_u32 a_off, t_u32 a_len, t_u32 b_off, t_u32 b_len);

/*
 * Compensated summation (CP 6.11), defined in core/t_rtmath/t_rtmath_f64.c,
 * which a build links only when the program calls one of the two. The
 * order (W lanes of Neumaier steps, combined in lane order) is documented
 * line by line in core/t_rtmath/t_rtmath.h, so a SIMD kernel with the same
 * lane width returns the same bits. lanes is 1, 2, 4 or 8; t_f64_sum uses 4.
 * x points to n doubles (NULL only when n == 0); n == 0 returns +0.0.
 */
double t_f64_sum_lanes(const double *x, t_u32 n, t_u32 lanes);
double t_f64_sum(const double *x, t_u32 n);

/*
 * Saturating Q15/Q31 fixed point (CP 6.12), defined in core/t_fixed (a
 * program that calls them depends on that slice). t_q15 is value / 2^15 in
 * a t_i16, t_q31 is value / 2^31 in a t_i32. Each function returns the exact
 * result clamped to the type's range; mul rounds to nearest, ties away from
 * zero; shl saturates; shr is floor(a / 2^n); any shift count is accepted
 * (above 15 or 31 it acts as 15 or 31). Full contract: core/t_fixed/t_fixed.h.
 */
typedef t_i16 t_q15;
typedef t_i32 t_q31;
t_q15 t_q15_add(t_q15 a, t_q15 b);
t_q15 t_q15_sub(t_q15 a, t_q15 b);
t_q15 t_q15_mul(t_q15 a, t_q15 b);
t_q15 t_q15_shl(t_q15 a, t_u32 n);
t_q15 t_q15_shr(t_q15 a, t_u32 n);
t_q31 t_q31_add(t_q31 a, t_q31 b);
t_q31 t_q31_sub(t_q31 a, t_q31 b);
t_q31 t_q31_mul(t_q31 a, t_q31 b);
t_q31 t_q31_shl(t_q31 a, t_u32 n);
t_q31 t_q31_shr(t_q31 a, t_u32 n);

#endif /* TARTARUS_H */
