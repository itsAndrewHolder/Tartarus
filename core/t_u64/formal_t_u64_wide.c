/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/*
 * CBMC proofs for the pair backend (CP 6.4), part 4 of 4: the branch of
 * t_u64_divmod_u32 where the shifted remainder exceeds 32 bits, reached
 * only by divisors above 2^31. No multiplier is involved, so the proof
 * covers every such divisor.
 */
/*
 * For every d above 2^31 and every r0 < d, n = k * d + r0 (k = 2, 3) is built
 * by addition alone; the long division then shifts a remainder past 32 bits
 * (the wide-remainder branch) and must return q == k and r == r0.
 */
static void prove_wide(void)
{
    t_u32 d = t_nondet_u32() | (t_u32)0x80000001UL;
    t_u32 r0 = t_nondet_u32();
    t_u32 r = (t_u32)0xFFFFFFFFUL;
    t_u64 dd;
    t_u64 q;

    if (r0 >= d) {
        r0 = d - (t_u32)1U;
    }
    dd = t_u64_add(t_u64_from_u32(d), t_u64_from_u32(d));
    q = t_u64_divmod_u32(t_u64_add(dd, t_u64_from_u32(r0)), d, &r);
    t_assert(t_u64_eq(q, t_u64_from_u32((t_u32)2U)) == T_TRUE);
    t_assert(r == r0);
    r = (t_u32)0xFFFFFFFFUL;
    q = t_u64_divmod_u32(t_u64_add(t_u64_add(dd, t_u64_from_u32(d)), t_u64_from_u32(r0)), d, &r);
    t_assert(t_u64_eq(q, t_u64_from_u32((t_u32)3U)) == T_TRUE);
    t_assert(r == r0);
}

int main(void)
{
    prove_wide();
    return 0;
}
