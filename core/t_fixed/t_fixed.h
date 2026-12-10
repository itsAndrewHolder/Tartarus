/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_FIXED_H
#define T_FIXED_H

#include "tartarus.h"

/*
 * Saturating Q15 and Q31 fixed point (CP 6.12). t_q15 is a t_i16 read as
 * value / 2^15 (range -1 .. 1 - 2^-15); t_q31 is a t_i32 read as
 * value / 2^31. The types and the ten functions are declared in
 * tartarus.h (the runtime header, like t_ranges_disjoint), repeated here.
 *
 * Every function returns the exact mathematical result clamped to the
 * type's range: T_Q15_MIN .. T_Q15_MAX or T_Q31_MIN .. T_Q31_MAX. No step
 * relies on signed overflow (sums are range-checked before they are formed,
 * products use unsigned magnitudes), no long long, no float, and the
 * multiplies use 8-bit limbs so no lane calls a compiler multiply helper
 * (Open Watcom's 16-bit target calls __I4M/__U4M for any 32-bit product).
 * All ten are @tartarus-hot: L4-asm-check finds no compiler helper call on
 * any lane; the only calls are t_assert invariant checks, which CBMC proves.
 *
 * add, sub: a + b, a - b, saturated.
 * mul:      a * b / 2^15 (Q15) or a * b / 2^31 (Q31), rounded to nearest
 *           with ties away from zero, then saturated. The only product
 *           that saturates is MIN * MIN (exactly +1), which gives MAX.
 * shl:      a * 2^n, saturated. Any n is accepted: counts above 15 (Q15)
 *           or 31 (Q31) give the same result as 15 or 31, which is already
 *           the exact clamped value (MAX for a > 0, MIN for a < 0, 0 for 0).
 * shr:      floor(a / 2^n), the arithmetic shift right (it never saturates).
 *           Counts above 15 or 31 act as 15 or 31: 0 for a >= 0, -1 for
 *           a < 0, again the exact value.
 */

/* The Q15 limits: -32768 and 32767 (no <limits.h> dependence). */
extern const t_q15 T_Q15_MIN;
extern const t_q15 T_Q15_MAX;

/* The Q31 limits: -2147483648 and 2147483647. */
extern const t_q31 T_Q31_MIN;
extern const t_q31 T_Q31_MAX;

/* Return a + b saturated to the Q15 range. */
t_q15 t_q15_add(t_q15 a, t_q15 b);

/* Return a - b saturated to the Q15 range. */
t_q15 t_q15_sub(t_q15 a, t_q15 b);

/* Return a * b / 2^15, rounded to nearest (ties away from zero), saturated. */
t_q15 t_q15_mul(t_q15 a, t_q15 b);

/* Return a * 2^n saturated to the Q15 range; any n (above 15 acts as 15). */
t_q15 t_q15_shl(t_q15 a, t_u32 n);

/* Return floor(a / 2^n); any n (above 15 acts as 15). */
t_q15 t_q15_shr(t_q15 a, t_u32 n);

/* Return a + b saturated to the Q31 range. */
t_q31 t_q31_add(t_q31 a, t_q31 b);

/* Return a - b saturated to the Q31 range. */
t_q31 t_q31_sub(t_q31 a, t_q31 b);

/* Return a * b / 2^31, rounded to nearest (ties away from zero), saturated. */
t_q31 t_q31_mul(t_q31 a, t_q31 b);

/* Return a * 2^n saturated to the Q31 range; any n (above 31 acts as 31). */
t_q31 t_q31_shl(t_q31 a, t_u32 n);

/* Return floor(a / 2^n); any n (above 31 acts as 31). */
t_q31 t_q31_shr(t_q31 a, t_u32 n);

#endif /* T_FIXED_H */
