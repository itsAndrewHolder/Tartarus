/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * CBMC proof of the lane target t_f64_div (CP 9.13m): it equals the reference
 * t_f64_div_ref bit for bit, on every backend. Both signs and both exponents
 * are free (a normal dividend, a normal or subnormal divisor), so every
 * overflow and every shift of a subnormal quotient occurs. The significands
 * are two written-out patterns with three free low bits each: with any two
 * significands the 56-step division of the reference gives no answer within
 * the time limit. After that come quotients known beforehand.
 *
 * What the prover's arithmetic is: binary64 with one rounding, also where the
 * lane has an x87. There the operator and the reference agree wherever this
 * proof looks, so of the x87 backend it shows neither the rounding nor the
 * choice between the two: the lanes compare both by their test vectors. A
 * subnormal dividend is left out because CBMC 6.6.0 misrounds some of its
 * quotients (formal_t_f64_div.c names one).
 */

/* Known quotients, and the words of one: dividend, divisor and result. */
enum { ROWS = 7, ROW_WORDS = 6 };

/* The high word of a finite number: any sign, the fraction bits frac, and any
 * exponent field from lowest to the last finite one. */
static t_u32 finite_hi(t_u32 frac, t_u32 lowest)
{
    t_u32 bits = t_nondet_u32();
    t_u32 field = bits & (t_u32)0x7FFU;

    if ((field < lowest) || (field == (t_u32)0x7FFU)) {
        field = (t_u32)1U;
    }
    return (bits & (t_u32)0x80000000UL) | (field << 20U) | frac;
}

/* The two divisions agree, and the quotient is a number or an infinity. */
static void prove_free_exponents(void)
{
    t_u32 ka = t_nondet_u32() & (t_u32)7U;
    t_u32 kb = t_nondet_u32() & (t_u32)7U;
    t_u32 ah = finite_hi((t_u32)0x5A5A5UL, (t_u32)1U);
    t_u32 bh = finite_hi((t_u32)0x0F0F0UL, (t_u32)0U);
    double a = t_f64_from_words(ah, (t_u32)0x3C3C3C38UL | ka);
    double b = t_f64_from_words(bh, (t_u32)0xA5A5A5A0UL | kb);
    t_u32 qh = (t_u32)0U;
    t_u32 ql = (t_u32)0U;
    t_u32 rh = (t_u32)0U;
    t_u32 rl = (t_u32)0U;

    t_f64_to_words(t_f64_div(a, b), &qh, &ql);
    t_f64_to_words(t_f64_div_ref(a, b), &rh, &rl);
    t_assert(((qh == rh) && (ql == rl)) ? T_TRUE : T_FALSE);
    t_assert(((qh & (t_u32)0x7FFFFFFFUL) <= (t_u32)0x7FF00000UL) ? T_TRUE : T_FALSE);
}

/* The quotients of the written-out pairs. */
static void prove_known(void)
{
    static const t_u32 known[ROWS][ROW_WORDS] = {
        /* 1 / 3, rounded to nearest. */
        { (t_u32)0x3FF00000UL, (t_u32)0U, (t_u32)0x40080000UL, (t_u32)0U,
          (t_u32)0x3FD55555UL, (t_u32)0x55555555UL },
        /* -10 / 4 = -2.5, exact. */
        { (t_u32)0xC0240000UL, (t_u32)0U, (t_u32)0x40100000UL, (t_u32)0U,
          (t_u32)0xC0040000UL, (t_u32)0U },
        /* The smallest normal number / 2: subnormal and exact. */
        { (t_u32)0x00100000UL, (t_u32)0U, (t_u32)0x40000000UL, (t_u32)0U,
          (t_u32)0x00080000UL, (t_u32)0U },
        /* One unit above it / 2: a tie, rounded down to the even neighbour. */
        { (t_u32)0x00100000UL, (t_u32)1U, (t_u32)0x40000000UL, (t_u32)0U,
          (t_u32)0x00080000UL, (t_u32)0U },
        /* Three units above it / 2: a tie, rounded up to the even neighbour. */
        { (t_u32)0x00100000UL, (t_u32)3U, (t_u32)0x40000000UL, (t_u32)0U,
          (t_u32)0x00080000UL, (t_u32)2U },
        /* The largest number / 0.5: an infinity by overflow. */
        { (t_u32)0x7FEFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x3FE00000UL, (t_u32)0U,
          (t_u32)0x7FF00000UL, (t_u32)0U },
        /* -0 / 3 = -0. */
        { (t_u32)0x80000000UL, (t_u32)0U, (t_u32)0x40080000UL, (t_u32)0U,
          (t_u32)0x80000000UL, (t_u32)0U }
    };
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)ROWS; ++i) {
        double a = t_f64_from_words(known[i][0], known[i][1]);
        double b = t_f64_from_words(known[i][2], known[i][3]);
        t_u32 qh = (t_u32)0U;
        t_u32 ql = (t_u32)0U;

        t_f64_to_words(t_f64_div(a, b), &qh, &ql);
        t_assert((qh == known[i][4]) ? T_TRUE : T_FALSE);
        t_assert((ql == known[i][5]) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_free_exponents();
    prove_known();
    return 0;
}
