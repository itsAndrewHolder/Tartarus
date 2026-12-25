/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * Pair backend (CP 6.4): a t_u64 is two t_u32 halves. No step wraps: every
 * carry and borrow is computed explicitly, every shift count is in 0..31
 * and masks the bits it would drop first. The multiply uses 8-bit limbs so
 * each partial product is a 16-bit unsigned multiply (a 32-bit multiply is
 * a runtime helper call on 16-bit DOS); the division is bit-serial and uses
 * neither '*' nor '/'.
 */

/* @tartarus-hot */
t_u64 t_u64_from_u32(t_u32 v)
{
    t_u64 r;
    r.lo = v;
    r.hi = (t_u32)0U;
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_add(t_u64 a, t_u64 b)
{
    t_u64 r;
    t_u32 room = (t_u32)0xFFFFFFFFUL - a.lo;
    t_u32 carry = (t_u32)0U;

    if (b.lo > room) {
        r.lo = (b.lo - room) - (t_u32)1U;
        carry = (t_u32)1U;
    } else {
        r.lo = a.lo + b.lo;
    }
    room = (t_u32)0xFFFFFFFFUL - a.hi;
    if (b.hi > room) {
        r.hi = (b.hi - room) - (t_u32)1U;
    } else {
        r.hi = a.hi + b.hi;
    }
    /* The low half carried out exactly when it came out below a.lo. */
    t_assert((carry != (t_u32)0U) == (r.lo < a.lo));
    if (carry != (t_u32)0U) {
        if (r.hi == (t_u32)0xFFFFFFFFUL) {
            r.hi = (t_u32)0U;
        } else {
            r.hi = r.hi + (t_u32)1U;
        }
    }
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_sub(t_u64 a, t_u64 b)
{
    t_u64 r;
    t_u32 borrow = (t_u32)0U;

    if (a.lo >= b.lo) {
        r.lo = a.lo - b.lo;
    } else {
        r.lo = ((t_u32)0xFFFFFFFFUL - (b.lo - a.lo)) + (t_u32)1U;
        borrow = (t_u32)1U;
    }
    if (a.hi >= b.hi) {
        r.hi = a.hi - b.hi;
    } else {
        r.hi = ((t_u32)0xFFFFFFFFUL - (b.hi - a.hi)) + (t_u32)1U;
    }
    /* The low half borrowed exactly when it came out above a.lo. */
    t_assert((borrow != (t_u32)0U) == (r.lo > a.lo));
    if (borrow != (t_u32)0U) {
        if (r.hi == (t_u32)0U) {
            r.hi = (t_u32)0xFFFFFFFFUL;
        } else {
            r.hi = r.hi - (t_u32)1U;
        }
    }
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_mul_32x32(t_u32 a, t_u32 b)
{
    t_u16 al[4];
    t_u16 bl[4];
    t_u32 col[8];
    t_u32 carry = (t_u32)0U;
    t_u32 sh = (t_u32)0U;
    t_u32 i;
    t_u32 j;
    t_u64 r;

    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        al[i] = (t_u16)((a >> sh) & (t_u32)0xFFU);
        bl[i] = (t_u16)((b >> sh) & (t_u32)0xFFU);
        sh += (t_u32)8U;
    }
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        col[i] = (t_u32)0U;
    }
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        for (j = (t_u32)0U; j < (t_u32)4U; ++j) {
            t_u16 p = (t_u16)(al[i] * bl[j]);
            col[i + j] += (t_u32)p;
        }
    }
    r.lo = (t_u32)0U;
    r.hi = (t_u32)0U;
    sh = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        t_u32 s = col[i] + carry;
        t_u32 byte = s & (t_u32)0xFFU;
        carry = s >> (t_u32)8U;
        if (i < (t_u32)4U) {
            r.lo |= byte << sh;
        } else {
            r.hi |= byte << sh;
        }
        sh += (t_u32)8U;
        if (sh == (t_u32)32U) {
            sh = (t_u32)0U;
        }
    }
    /* A 32x32 product always fits in 64 bits. */
    t_assert(carry == (t_u32)0U);
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_shl(t_u64 a, t_u32 n)
{
    t_u64 r;

    t_assert((n < (t_u32)64U) ? T_TRUE : T_FALSE);
    r.lo = (t_u32)0U;
    r.hi = (t_u32)0U;
    if (n == (t_u32)0U) {
        r = a;
    } else if (n < (t_u32)32U) {
        t_u32 keep = ((t_u32)1U << ((t_u32)32U - n)) - (t_u32)1U;
        r.hi = ((a.hi & keep) << n) | (a.lo >> ((t_u32)32U - n));
        r.lo = (a.lo & keep) << n;
    } else if (n == (t_u32)32U) {
        r.hi = a.lo;
    } else if (n < (t_u32)64U) {
        t_u32 s = n - (t_u32)32U;
        t_u32 keep = ((t_u32)1U << ((t_u32)32U - s)) - (t_u32)1U;
        r.hi = (a.lo & keep) << s;
    } else {
        /* n out of range: the assert above failed, and the result stays zero. */
    }
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_shr(t_u64 a, t_u32 n)
{
    t_u64 r;

    t_assert((n < (t_u32)64U) ? T_TRUE : T_FALSE);
    r.lo = (t_u32)0U;
    r.hi = (t_u32)0U;
    if (n == (t_u32)0U) {
        r = a;
    } else if (n < (t_u32)32U) {
        t_u32 keep = ((t_u32)1U << n) - (t_u32)1U;
        r.lo = (a.lo >> n) | ((a.hi & keep) << ((t_u32)32U - n));
        r.hi = a.hi >> n;
    } else if (n == (t_u32)32U) {
        r.lo = a.hi;
    } else if (n < (t_u32)64U) {
        r.lo = a.hi >> (n - (t_u32)32U);
    } else {
        /* n out of range: the assert above failed, and the result stays zero. */
    }
    return r;
}

/* @tartarus-hot */
t_i32 t_u64_cmp(t_u64 a, t_u64 b)
{
    t_i32 r = (t_i32)0;

    if (a.hi != b.hi) {
        r = (a.hi < b.hi) ? (t_i32)-1 : (t_i32)1;
    } else if (a.lo != b.lo) {
        r = (a.lo < b.lo) ? (t_i32)-1 : (t_i32)1;
    } else {
        /* Equal halves: r stays 0. */
    }
    return r;
}

/* @tartarus-hot */
t_bool t_u64_eq(t_u64 a, t_u64 b)
{
    t_bool r = T_FALSE;

    if ((a.hi == b.hi) && (a.lo == b.lo)) {
        r = T_TRUE;
    }
    return r;
}

/* @tartarus-hot */
t_u64 t_u64_divmod_u32(t_u64 n, t_u32 d, t_u32 *rem)
{
    t_u64 q;
    t_u32 r = (t_u32)0U;
    t_u32 word = n.hi;
    t_u32 i = (t_u32)0U;

    t_assert((d != (t_u32)0U) ? T_TRUE : T_FALSE);
    t_assert((rem != NULL) ? T_TRUE : T_FALSE);
    q.lo = (t_u32)0U;
    q.hi = (t_u32)0U;
    if (d == (t_u32)0U) {
        i = (t_u32)64U;
    } else if (n.hi < d) {
        /* The high quotient half is zero: start from the low word. */
        r = n.hi;
        word = n.lo;
        i = (t_u32)32U;
    } else {
        /* Full 64-step long division. */
    }
    while (i < (t_u32)64U) {
        t_u32 top = r >> (t_u32)31U;
        t_u32 bit = word >> (t_u32)31U;
        word = (word & (t_u32)0x7FFFFFFFUL) << (t_u32)1U;
        r = ((r & (t_u32)0x7FFFFFFFUL) << (t_u32)1U) | bit;
        q.hi = ((q.hi & (t_u32)0x7FFFFFFFUL) << (t_u32)1U) | (q.lo >> (t_u32)31U);
        q.lo = (q.lo & (t_u32)0x7FFFFFFFUL) << (t_u32)1U;
        if ((top != (t_u32)0U) || (r >= d)) {
            /* With top set the true remainder is 2^32 + r < 2d, so r < d. */
            if (r >= d) {
                r = r - d;
            } else {
                r = ((t_u32)0xFFFFFFFFUL - (d - r)) + (t_u32)1U;
            }
            q.lo |= (t_u32)1U;
        }
        ++i;
        if (i == (t_u32)32U) {
            word = n.lo;
        }
    }
    if (rem != NULL) {
        *rem = r;
    }
    return q;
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
