/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * CBMC proofs for the pair backend (CP 6.4), part 1 of 4: add, sub, cmp,
 * eq, from_u32 and both shifts against a reference that holds a 64-bit
 * value as four 16-bit limbs (each a t_u32 below 2^16, least significant
 * first) and computes with schoolbook carries, so no reference step wraps.
 * Every input is symbolic: every pair of 64-bit values and every shift
 * count in 0..63. The multiply and the division are in formal_t_u64_mul.c,
 * formal_t_u64_div.c and formal_t_u64_wide.c (one CBMC run each).
 */
typedef struct ref64_s {
    t_u32 l[4];
} ref64;

static t_u64 sym64(void)
{
    t_u64 hi = t_u64_shl(t_u64_from_u32(t_nondet_u32()), (t_u32)32U);
    return t_u64_add(hi, t_u64_from_u32(t_nondet_u32()));
}

static ref64 ref_of(t_u64 a)
{
    ref64 r;
    r.l[0] = t_u64_lo(a) & (t_u32)0xFFFFU;
    r.l[1] = (t_u64_lo(a) >> (t_u32)16U) & (t_u32)0xFFFFU;
    r.l[2] = t_u64_hi(a) & (t_u32)0xFFFFU;
    r.l[3] = (t_u64_hi(a) >> (t_u32)16U) & (t_u32)0xFFFFU;
    return r;
}

static t_bool ref_is(ref64 r, t_u64 a)
{
    ref64 x = ref_of(a);
    t_bool same = T_TRUE;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        if (x.l[i] != r.l[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

static ref64 ref_add(ref64 a, ref64 b)
{
    ref64 r;
    t_u32 carry = (t_u32)0U;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 s = a.l[i] + b.l[i] + carry;
        r.l[i] = s & (t_u32)0xFFFFU;
        carry = s >> (t_u32)16U;
    }
    return r;
}

static ref64 ref_sub(ref64 a, ref64 b)
{
    ref64 r;
    t_u32 borrow = (t_u32)0U;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 s = (a.l[i] + (t_u32)0x10000UL) - (b.l[i] + borrow);
        r.l[i] = s & (t_u32)0xFFFFU;
        borrow = (s >> (t_u32)16U) ^ (t_u32)1U;
    }
    return r;
}

static t_u32 ref_bit(ref64 a, t_u32 k)
{
    return (a.l[k >> (t_u32)4U] >> (k & (t_u32)15U)) & (t_u32)1U;
}

/* Bit-by-bit shift: left when left is T_TRUE, else right. */
static ref64 ref_shift(ref64 a, t_u32 n, t_bool left)
{
    ref64 r;
    t_u32 k;
    for (k = (t_u32)0U; k < (t_u32)4U; ++k) {
        r.l[k] = (t_u32)0U;
    }
    for (k = (t_u32)0U; k < (t_u32)64U; ++k) {
        t_u32 b = (t_u32)0U;
        if (left == T_TRUE) {
            if (k >= n) {
                b = ref_bit(a, k - n);
            }
        } else {
            if ((k + n) < (t_u32)64U) {
                b = ref_bit(a, k + n);
            }
        }
        r.l[k >> (t_u32)4U] |= b << (k & (t_u32)15U);
    }
    return r;
}

static t_i32 ref_cmp(ref64 a, ref64 b)
{
    t_i32 r = (t_i32)0;
    t_u32 i;
    for (i = (t_u32)4U; i > (t_u32)0U; --i) {
        if (r == (t_i32)0) {
            if (a.l[i - (t_u32)1U] < b.l[i - (t_u32)1U]) {
                r = (t_i32)-1;
            } else if (a.l[i - (t_u32)1U] > b.l[i - (t_u32)1U]) {
                r = (t_i32)1;
            } else {
                r = (t_i32)0;
            }
        }
    }
    return r;
}

static void prove_add_sub_cmp(void)
{
    t_u64 a = sym64();
    t_u64 b = sym64();
    ref64 ra = ref_of(a);
    ref64 rb = ref_of(b);
    t_u64 s = t_u64_add(a, b);

    t_assert(ref_is(ref_add(ra, rb), s) == T_TRUE);
    t_assert(ref_is(ref_sub(ra, rb), t_u64_sub(a, b)) == T_TRUE);
    t_assert(t_u64_eq(t_u64_sub(s, b), a) == T_TRUE);
    t_assert(t_u64_cmp(a, b) == ref_cmp(ra, rb));
    t_assert(t_u64_eq(a, b) == ((ref_cmp(ra, rb) == (t_i32)0) ? T_TRUE : T_FALSE));
    t_assert(t_u64_lo(t_u64_from_u32(t_u64_lo(a))) == t_u64_lo(a));
    t_assert(t_u64_hi(t_u64_from_u32(t_u64_lo(a))) == (t_u32)0U);
}

static void prove_shift(void)
{
    t_u64 a = sym64();
    t_u32 n = t_nondet_u32() & (t_u32)63U;
    ref64 ra = ref_of(a);
    t_u64 l = t_u64_shl(a, n);
    t_u64 r = t_u64_shr(a, n);

    t_assert(ref_is(ref_shift(ra, n, T_TRUE), l) == T_TRUE);
    t_assert(ref_is(ref_shift(ra, n, T_FALSE), r) == T_TRUE);
    /* Round trips: shr undoes shl when the top n bits of a are clear, and
     * shl undoes shr when the low n bits of a are clear. */
    if (n != (t_u32)0U) {
        if (t_u64_eq(t_u64_shr(a, (t_u32)64U - n), t_u64_from_u32((t_u32)0U)) == T_TRUE) {
            t_assert(t_u64_eq(t_u64_shr(l, n), a) == T_TRUE);
        }
        if (t_u64_eq(t_u64_shl(a, (t_u32)64U - n), t_u64_from_u32((t_u32)0U)) == T_TRUE) {
            t_assert(t_u64_eq(t_u64_shl(r, n), a) == T_TRUE);
        }
    }
}

int main(void)
{
    prove_add_sub_cmp();
    prove_shift();
    return 0;
}
