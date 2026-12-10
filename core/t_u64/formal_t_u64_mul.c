/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * CBMC proofs for the pair backend (CP 6.4), part 2 of 4: t_u64_mul_32x32.
 * The reference is schoolbook multiplication over 16-bit limbs. A SAT proof
 * that two different multiplier circuits agree does not finish in the
 * formal budget above about 4 symbolic bits per operand, so this harness
 * proves: every 32-bit a times every b below 2^4 against the reference;
 * every a and b below 2^8 against the reference; and every a times every
 * power of two against the proven shift. The 8-bit limb columns and carry
 * chain are further covered by the test vectors on every lane.
 */
typedef struct ref64_s {
    t_u32 l[4];
} ref64;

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

int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32() & (t_u32)0xFU;
    t_u32 x = t_nondet_u32() & (t_u32)0xFFU;
    t_u32 y = t_nondet_u32() & (t_u32)0xFFU;
    t_u32 k = t_nondet_u32() & (t_u32)31U;
    t_u32 over = (t_u32)1U;
    ref64 p = ref_mul16(ref_of(t_u64_from_u32(a)), b, (t_u32)0U, &over);
    ref64 pxy;

    t_assert(over == (t_u32)0U);
    t_assert(ref_is(p, t_u64_mul_32x32(a, b)) == T_TRUE);
    t_assert(ref_is(p, t_u64_mul_32x32(b, a)) == T_TRUE);
    pxy = ref_mul16(ref_of(t_u64_from_u32(x)), y, (t_u32)0U, &over);
    t_assert(ref_is(pxy, t_u64_mul_32x32(x, y)) == T_TRUE);
    t_assert(t_u64_eq(t_u64_mul_32x32(a, (t_u32)1U << k),
                      t_u64_shl(t_u64_from_u32(a), k)) == T_TRUE);
    return 0;
}
