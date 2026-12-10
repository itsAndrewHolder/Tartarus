/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * CBMC proofs for the pair backend (CP 6.4), part 3 of 4: t_u64_divmod_u32.
 * For every 64-bit n: dividing by the constant 3 reconstructs n exactly
 * (q * d + r == n with no carry out, on the 16-bit limb reference) with
 * r < d; dividing by every power of two equals the proven shift and the
 * masked low bits. The wide-remainder branch (d above 2^31) is proven in
 * formal_t_u64_wide.c. For every nonzero 32-bit d and every n < d the quotient
 * is zero and the remainder n, and d / d is one. A symbolic divisor with a
 * symbolic 64-bit n needs a multiplier-equivalence proof the formal budget
 * cannot finish; the test vectors cover wide divisors.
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

/* r = a * m + c for m, c below 2^16; *over gets the carry out of limb 3. */
static ref64 ref_mul16(ref64 a, t_u32 m, t_u32 c, t_u32 *over)
{
    ref64 r;
    t_u32 carry = c;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 s = (a.l[i] * m) + carry;
        r.l[i] = s & (t_u32)0xFFFFU;
        carry = s >> (t_u32)16U;
    }
    *over = carry;
    return r;
}

static void prove_const(t_u64 n, t_u32 d)
{
    t_u32 r = (t_u32)0U;
    t_u32 over = (t_u32)1U;
    t_u64 q = t_u64_divmod_u32(n, d, &r);

    t_assert(r < d);
    t_assert(ref_is(ref_mul16(ref_of(q), d, r, &over), n) == T_TRUE);
    t_assert(over == (t_u32)0U);
}

int main(void)
{
    t_u64 n = sym64();
    t_u32 k = t_nondet_u32() & (t_u32)31U;
    t_u32 d = t_nondet_u32();
    t_u32 lo = t_nondet_u32();
    t_u32 r = (t_u32)1U;
    t_u64 q;

    if (d == (t_u32)0U) {
        d = (t_u32)1U;
    }
    if (lo >= d) {
        lo = d - (t_u32)1U;
    }

    prove_const(n, (t_u32)3U);

    q = t_u64_divmod_u32(n, (t_u32)1U << k, &r);
    t_assert(t_u64_eq(q, t_u64_shr(n, k)) == T_TRUE);
    t_assert(r == (t_u64_lo(n) & (((t_u32)1U << k) - (t_u32)1U)));

    r = (t_u32)0xFFFFFFFFUL;
    q = t_u64_divmod_u32(t_u64_from_u32(lo), d, &r);
    t_assert(t_u64_eq(q, t_u64_from_u32((t_u32)0U)) == T_TRUE);
    t_assert(r == lo);
    r = (t_u32)0xFFFFFFFFUL;
    q = t_u64_divmod_u32(t_u64_from_u32(d), d, &r);
    t_assert(t_u64_eq(q, t_u64_from_u32((t_u32)1U)) == T_TRUE);
    t_assert(r == (t_u32)0U);
    return 0;
}
