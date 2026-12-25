/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * Native backend (CP 6.5): compiled only on lanes whose registry entry says
 * u64_backend "native", which the registry allows only where the lane's
 * Dir 1.1 profile records a 64-bit unsigned long (LP64); the manifest's
 * static_checks entry re-proves sizeof(unsigned long) == 8 on every such
 * lane. The handle keeps the shared t_u64 layout so both backends share one
 * header and one API; each operation widens the halves to one t_u64n (the
 * lane's generated unsigned long, tartarus_types.h, CP 8.13),
 * works on it and splits the result. The compiler folds the widening and
 * the split (asserted by L4-asm-check: one add, one multiply).
 *
 * As in the pair backend no step wraps: the add and the subtract take the
 * wrapped result from an explicit room / borrow test (which the compiler
 * folds back into one instruction), and a left shift masks the bits it
 * would drop first. The add carries no in-body t_assert: a carry invariant
 * there is one the compiler cannot prove, so it would keep a compare and a
 * failure call in the hot path; L5-cbmc proves the add against the 16-bit
 * limb reference instead. The subtract and compare invariants fold away.
 */

/* Return a as one t_u64n (64 bits on every lane compiling this file). */
static t_u64n t_u64_word(t_u64 a)
{
    return (((t_u64n)a.hi) << 32U) | ((t_u64n)a.lo);
}

/* Return the handle holding the 64-bit value v. */
static t_u64 t_u64_make(t_u64n v)
{
    t_u64 r;
    r.lo = (t_u32)(v & 0xFFFFFFFFUL);
    r.hi = (t_u32)(v >> 32U);
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_from_u32(t_u32 v)
{
    return t_u64_make((t_u64n)v);
}

/* @tartarus-hot */
t_u64 t_u64_add(t_u64 a, t_u64 b)
{
    t_u64n x = t_u64_word(a);
    t_u64n y = t_u64_word(b);

    /* When the sum wraps, x >= 2^64 - y and x - (2^64 - y) is x + y - 2^64. */
    return t_u64_make((y > (~0UL - x)) ? (x - ((~0UL - y) + 1UL)) : (x + y));
}

/* @tartarus-hot */
t_u64 t_u64_sub(t_u64 a, t_u64 b)
{
    t_u64n x = t_u64_word(a);
    t_u64n y = t_u64_word(b);
    t_u64n r;
    t_bool borrow = T_FALSE;

    if (x >= y) {
        r = x - y;
    } else {
        r = (~0UL - (y - x)) + 1UL;
        borrow = T_TRUE;
    }
    /* The difference borrowed exactly when it came out above x. */
    t_assert((borrow == T_TRUE) == (r > x));
    return t_u64_make(r);
}

/* @tartarus-hot */
t_u64 t_u64_mul_32x32(t_u32 a, t_u32 b)
{
    /* Both factors are below 2^32, so the product fits in 64 bits. */
    return t_u64_make(((t_u64n)a) * ((t_u64n)b));
}

/* @tartarus-hot */
t_u64 t_u64_shl(t_u64 a, t_u32 n)
{
    t_u64n r = 0UL;

    t_assert((n < (t_u32)64U) ? T_TRUE : T_FALSE);
    if (n < (t_u32)64U) {
        r = (t_u64_word(a) & (~0UL >> n)) << n;
    }
    return t_u64_make(r);
}

/* @tartarus-hot */
t_u64 t_u64_shr(t_u64 a, t_u32 n)
{
    t_u64n r = 0UL;

    t_assert((n < (t_u32)64U) ? T_TRUE : T_FALSE);
    if (n < (t_u32)64U) {
        r = t_u64_word(a) >> n;
    }
    return t_u64_make(r);
}

/* @tartarus-hot */
t_i32 t_u64_cmp(t_u64 a, t_u64 b)
{
    t_u64n x = t_u64_word(a);
    t_u64n y = t_u64_word(b);
    t_i32 r = (t_i32)0;

    if (x < y) {
        r = (t_i32)-1;
    } else if (x > y) {
        r = (t_i32)1;
    } else {
        /* Equal: r stays 0. */
    }
    t_assert(((x == y) && (r == (t_i32)0)) || ((x != y) && (r != (t_i32)0)));
    return r;
}

/* @tartarus-hot */
t_bool t_u64_eq(t_u64 a, t_u64 b)
{
    t_bool r = T_FALSE;

    if (t_u64_word(a) == t_u64_word(b)) {
        r = T_TRUE;
    }
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_divmod_u32(t_u64 n, t_u32 d, t_u32 *rem)
{
    t_u64n q = 0UL;
    t_u64n r = 0UL;

    t_assert((d != (t_u32)0U) ? T_TRUE : T_FALSE);
    t_assert((rem != NULL) ? T_TRUE : T_FALSE);
    if (d != (t_u32)0U) {
        t_u64n x = t_u64_word(n);
        q = x / (t_u64n)d;
        r = x % (t_u64n)d;
    }
    if (rem != NULL) {
        *rem = (t_u32)r;
    }
    return t_u64_make(q);
}

/* @tartarus-hot */
t_u32 t_u64_lo(t_u64 a)
{
    return a.lo;
}

/* @tartarus-hot */
t_u32 t_u64_hi(t_u64 a)
{
    return a.hi;
}
