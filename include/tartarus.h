#ifndef TARTARUS_H
#define TARTARUS_H

/*
 * Tartarus Audited C89 Runtime Contract Header
 *
 * Provides portable assertions, constant-time/volatile memory zeroing,
 * cross-architecture Differential Execution trace emitters, CBMC symbolic
 * nondeterminism hooks, and audited modular 32-bit wrapping/rotation math.
 */

#include <stddef.h>
#include "tartarus_types.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Report an assertion failure and abort execution deterministically on the target. */
void t_assert_fail(const char *file, unsigned long line, const char *expr);
void t_assert(t_bool ok);
void t_hot_assert(t_bool ok);
void t_assert_fail_at(t_u32 site);

/* Zero len bytes at ptr via volatile byte stores so the compiler cannot elide wiping. */
void t_secure_zero(void *ptr, size_t len);

/* Emit a deterministic 32-bit unsigned trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_u32(const char *tag, t_u32 val);

/* Emit a deterministic 32-bit signed trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_i32(const char *tag, t_i32 val);

/* Return a symbolic 32-bit unsigned value under CBMC (__CPROVER__), or 0U natively. */
t_u32 t_nondet_u32(void);

/* Return a symbolic 8-bit unsigned value under CBMC (__CPROVER__), or 0U natively. */
t_u8 t_nondet_u8(void);

/* Return the JPL Rule 10 guarded 64-byte scratch buffer checked for canary integrity on DOS. */
t_u8 *t_canary_scratch(void);

/*
 * Audited modular 32-bit wrapping arithmetic and bit-rotation primitives.
 *
 * Dual-mode design (single source of truth verified in core/t_rtmath/):
 *   - Under C99+ or C++, static inline definitions with bodies byte-identical to
 *     core/t_rtmath/t_rtmath.c let optimizing compilers emit single CPU instructions
 *     (add/sub/ror) without LTO or cross-TU call overhead.
 *   - Under strict -std=c89 (or when TARTARUS_NO_INLINE_RTMATH is defined),
 *     external prototypes link directly against t_rtmath.c.
 */
#if !defined(TARTARUS_NO_INLINE_RTMATH) && \
    (defined(__cplusplus) || (defined(__STDC_VERSION__) && __STDC_VERSION__ >= 199901L))
#define TARTARUS_RTMATH_INLINE 1

/* Compute (a + b) mod 2^32 without unsigned integer wraparound UB. */
static inline t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

/* Compute (a - b) mod 2^32 without unsigned integer wraparound UB. */
static inline t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

/* Compute (a * b) mod 2^32 without unsigned integer wraparound UB. */
static inline t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}

/* Rotate 32-bit unsigned word x left by (n & 31) bits. */
static inline t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}

/* Rotate 32-bit unsigned word x right by (n & 31) bits. */
static inline t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}

#else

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

#endif

/*
 * Audited Tartarus Assertion Primitives (the only 2 function-like macros
 * permitted under Layer 1 rules). T_ASSERT remains active in all builds.
 */
#define T_STATIC_ASSERT(cond, tag) \
    extern int t_static_assert_##tag[(cond) ? 1 : -1]

#ifdef __CPROVER__
void __CPROVER_assert(int assertion, const char *description);
#define T_ASSERT(cond) __CPROVER_assert((cond), #cond)
#else
#define T_ASSERT(cond) \
    do { \
        if (!(cond)) { \
            t_assert_fail(__FILE__, (unsigned long)__LINE__, #cond); \
        } \
    } while (0)
#endif

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_H */
