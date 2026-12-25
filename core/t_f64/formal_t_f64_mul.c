/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * CBMC proofs for the t_f64 reference (CP 6.10a), part 2 of 3: equality
 * with IEEE 754 binary64 multiplication as CBMC models it (bit-precise,
 * round to nearest, ties to even). The lane target t_f64_mul gives the same
 * product (CP 9.13m); as CBMC rounds once also where the lane has an x87,
 * neither the x87's rounding nor its choice is shown. Signs and both 11-bit exponent fields are
 * fully symbolic, so every exponent pair is covered: normal, subnormal,
 * zero, infinity and NaN operands, overflow, and every subnormal result
 * shift, with the rounding position (guard and sticky) at every bit of the
 * product. A SAT proof that two 53-bit multipliers agree does not finish
 * in the formal budget, so the significands are fixed patterns with a few
 * symbolic bits: low bits (sticky and guard vary) in one proof, top bits
 * with zeros below (exact ties occur) in the other. The host vector run
 * (TestF64Mul) covers full significands.
 */

static t_bool same_or_both_nan(t_u32 h1, t_u32 l1, t_u32 h2, t_u32 l2)
{
    t_bool n1 = ((((h1 >> 20) & (t_u32)0x7FFU) == (t_u32)0x7FFU) &&
                 (((h1 & (t_u32)0x000FFFFFUL) | l1) != (t_u32)0U)) ? T_TRUE : T_FALSE;
    t_bool n2 = ((((h2 >> 20) & (t_u32)0x7FFU) == (t_u32)0x7FFU) &&
                 (((h2 & (t_u32)0x000FFFFFUL) | l2) != (t_u32)0U)) ? T_TRUE : T_FALSE;
    if ((n1 == T_TRUE) && (n2 == T_TRUE)) {
        return T_TRUE;
    }
    return ((h1 == h2) && (l1 == l2)) ? T_TRUE : T_FALSE;
}

/* hi word with a symbolic sign and exponent and the given top fraction. */
static t_u32 sym_hi(t_u32 frac_hi)
{
    t_u32 se = t_nondet_u32() & (t_u32)0xFFFU;
    return (se << 20) | frac_hi;
}

static void check_pair(t_u32 ah, t_u32 al, t_u32 bh, t_u32 bl)
{
    double a = t_f64_from_words(ah, al);
    double b = t_f64_from_words(bh, bl);
    double want = a * b;
    t_u32 wh;
    t_u32 wl;
    t_u32 rh;
    t_u32 rl;
    t_u32 lh;
    t_u32 ll;
    t_f64_to_words(want, &wh, &wl);
    t_f64_to_words(t_f64_mul_ref(a, b), &rh, &rl);
    t_assert(same_or_both_nan(wh, wl, rh, rl) == T_TRUE);
    t_f64_to_words(t_f64_mul(a, b), &lh, &ll);
    t_assert(same_or_both_nan(wh, wl, lh, ll) == T_TRUE);
}

static void prove_low_bits(void)
{
    t_u32 ka = t_nondet_u32() & (t_u32)0x7U;
    t_u32 kb = t_nondet_u32() & (t_u32)0x7U;
    check_pair(sym_hi((t_u32)0x5A5A5UL), (t_u32)0x3C3C3C38UL | ka,
               sym_hi((t_u32)0x0F0F0UL), (t_u32)0xA5A5A5A0UL | kb);
}

static void prove_ties(void)
{
    t_u32 ka = (t_nondet_u32() & (t_u32)0xFU) << 16;
    t_u32 kb = (t_nondet_u32() & (t_u32)0xFU) << 16;
    check_pair(sym_hi(ka), (t_u32)0U, sym_hi(kb), (t_u32)0U);
}

int main(void)
{
    prove_low_bits();
    prove_ties();
    return 0;
}
