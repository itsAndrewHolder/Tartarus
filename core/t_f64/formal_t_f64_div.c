/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * CBMC proofs for the t_f64 reference (CP 6.10b), part 3 of 3: equality
 * with IEEE 754 binary64 division as CBMC models it (bit-precise, round to
 * nearest, ties to even). Signs and both 11-bit exponent fields are
 * symbolic: every divisor exponent field against every nonzero dividend
 * exponent field (see below for subnormal and zero dividends), so overflow,
 * underflow and every subnormal result shift are covered. The oracle's own
 * a / b runs only where both operands are finite and nonzero (CP 8.11b,
 * Dir 4.15: no unguarded native divide), and there the results must be
 * equal bit for bit; a zero, infinite or NaN operand still runs the
 * reference (its special-case code), whose results formal_t_f64_special.c
 * proves for every pattern. The 56-step long division runs to completion in every case
 * (CBMC's unwinding assertions prove the loop bound), and the shared
 * rounding tail sees every quotient position. As for multiplication, the
 * significands are fixed patterns with a few symbolic bits: low bits
 * (remainder, guard and sticky vary) in one proof, and a power-of-two
 * divisor with symbolic top dividend bits (exact quotients, so exact ties
 * in the subnormal range) in the other. TestF64Div covers full
 * significands on the host.
 *
 * The dividend is a normal number or a special (exponent field nonzero):
 * CBMC 6.6.0's bit-precise double division misrounds some quotients of a
 * subnormal dividend (it rounds 0005a5a53c3c3c3e / 1fe0f0f0a5a5a5a6 to
 * 2005555425ed043e; the exact quotient is 0.004 ulp above ...043d, which
 * SSE2 returns), so it is no oracle there. Subnormal dividends are covered
 * by TestF64Div against SSE2 and by the normalisation step, which
 * formal_t_f64_mul.c proves for every subnormal operand; zero dividends by
 * formal_t_f64_special.c.
 */

/* T_TRUE when hi:lo is finite and nonzero. */
static t_bool finite_nonzero(t_u32 hi, t_u32 lo)
{
    t_u32 mag = hi & (t_u32)0x7FFFFFFFUL;
    return ((mag < (t_u32)0x7FF00000UL) && ((mag | lo) != (t_u32)0U)) ? T_TRUE : T_FALSE;
}

/* hi word with a symbolic sign and exponent and the given top fraction. */
static t_u32 sym_hi(t_u32 frac_hi)
{
    t_u32 se = t_nondet_u32() & (t_u32)0xFFFU;
    return (se << 20) | frac_hi;
}

/* hi word as sym_hi, with a nonzero exponent field (normal, inf or NaN). */
static t_u32 sym_hi_not_subnormal(t_u32 frac_hi)
{
    t_u32 hi = sym_hi(frac_hi);
    t_assume((hi & (t_u32)0x7FF00000UL) != (t_u32)0U);
    return hi;
}

static void check_pair(t_u32 ah, t_u32 al, t_u32 bh, t_u32 bl)
{
    double a = t_f64_from_words(ah, al);
    double b = t_f64_from_words(bh, bl);
    double want = 0.0;
    t_u32 wh;
    t_u32 wl;
    t_u32 rh;
    t_u32 rl;
    t_f64_to_words(t_f64_div_ref(a, b), &rh, &rl);
    if ((finite_nonzero(ah, al) == T_TRUE) && (finite_nonzero(bh, bl) == T_TRUE)) {
        t_assert(b != 0.0);
        want = a / b;
        t_f64_to_words(want, &wh, &wl);
        t_assert((wh == rh) && (wl == rl));
    }
}

static void prove_low_bits(void)
{
    t_u32 ka = t_nondet_u32() & (t_u32)0x7U;
    t_u32 kb = t_nondet_u32() & (t_u32)0x7U;
    check_pair(sym_hi_not_subnormal((t_u32)0x5A5A5UL), (t_u32)0x3C3C3C38UL | ka,
               sym_hi((t_u32)0x0F0F0UL), (t_u32)0xA5A5A5A0UL | kb);
}

static void prove_pow2_divisor(void)
{
    t_u32 ka = (t_nondet_u32() & (t_u32)0xFU) << 16;
    check_pair(sym_hi_not_subnormal(ka), (t_u32)0x00000003UL, sym_hi((t_u32)0U), (t_u32)0U);
}

int main(void)
{
    prove_low_bits();
    prove_pow2_divisor();
    return 0;
}
