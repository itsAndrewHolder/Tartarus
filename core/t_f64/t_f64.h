/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_F64_H
#define T_F64_H

#include "tartarus.h"

/*
 * Correctly rounded binary64 arithmetic on every lane (CP 6.10a, 6.10b,
 * D10). Tier 0 slices multiply and divide doubles only through t_f64_mul
 * and t_f64_div (lint rule T-L1-F64-OP).
 *
 * The references, t_f64_mul_ref and t_f64_div_ref, are the spec: integer-only C89 that is
 * correct for every input and assumes nothing about the lane's floating
 * point (no double arithmetic inside; bits move through an unsigned char
 * byte view). Each rounds the exact result once, to nearest with ties to
 * even, like IEEE 754 binary64 multiplication and division.
 *
 * t_f64_mul and t_f64_div are the lane targets, chosen per lane by the registry field
 * float_eval and proven equal to the reference (host vector runs, L4-diff-
 * exec on every lane, CBMC on the reference):
 *   binary64 lanes (SSE2, SPARC): the bare operator, a * b or a / b.
 *   x87 lanes (Open Watcom dos16/dos32, 53-bit precision control): the
 *     hardware result, then the reference when the stored result is zero,
 *     subnormal, DBL_MIN exactly, infinite or NaN.
 *
 * Why that x87 trigger is complete. The lane's float_eval=x87 record is
 * probed (TestFloatEvalProfile): one rounding of a normal-range sum, so the
 * x87 runs at 53-bit precision, and two roundings of a subnormal product.
 * At 53-bit precision the x87 rounds the exact product once to a 53-bit
 * significand but keeps a 15-bit exponent. Where the exact product's
 * magnitude is at least DBL_MIN, both models round the same value to the
 * same 53-bit grid: the register value is the binary64 result, or a finite
 * value of 2^1024 or more where binary64 overflows, which stores as an
 * infinity. Where it is below DBL_MIN, binary64 rounds once on the
 * subnormal grid while the x87 rounds to 53 bits and again when storing;
 * rounding is monotonic and DBL_MIN is representable, so the stored value
 * is zero, subnormal or exactly DBL_MIN. Every product that can differ
 * therefore stores as zero, subnormal, DBL_MIN, an infinity (or a NaN), and
 * those take the reference. Any other stored product has an in-range
 * exponent and 53 significant bits, so it is the correct result and equals
 * the register value the target may return. Zero, infinite and NaN
 * operands also take the reference, which is correct for them. The same
 * argument holds word for word for a quotient: the x87 rounds the exact
 * quotient once to 53 bits with the wider exponent (division by zero
 * stores as an infinity, 0 / 0 as a NaN), so t_f64_div uses the same
 * trigger.
 *
 * NaN results: any NaN (payloads are never compared, Q35); the reference
 * returns the quiet NaN 7ff8000000000000.
 */

/* Return the high and low 32-bit words of v's binary64 bit pattern (sign,
 * 11-bit exponent and the top 20 fraction bits in *hi; the low 32 fraction
 * bits in *lo). hi and lo must point to writable t_u32 objects. */
void t_f64_to_words(double v, t_u32 *hi, t_u32 *lo);

/* Return the double whose binary64 bit pattern is hi:lo. */
double t_f64_from_words(t_u32 hi, t_u32 lo);

/* Return a * b correctly rounded (the reference; integer-only). */
double t_f64_mul_ref(double a, double b);

/* Return a * b correctly rounded (the lane target; equal to t_f64_mul_ref). */
double t_f64_mul(double a, double b);

/* Return a / b correctly rounded (the reference; integer-only). Division
 * by zero gives a signed infinity, 0 / 0 and infinity / infinity a NaN. */
double t_f64_div_ref(double a, double b);

/* Return a / b correctly rounded (the lane target; equal to t_f64_div_ref). */
double t_f64_div(double a, double b);

#endif /* T_F64_H */
