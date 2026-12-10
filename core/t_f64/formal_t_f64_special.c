/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * CBMC proofs for the t_f64 references (CP 6.10a, 6.10b), part 1 of 3:
 * special operands, for every bit pattern of the other operand. NaN times anything
 * and infinity times zero give a NaN; infinity times a nonzero non-NaN gives
 * an infinity with the xor of the signs; zero times a finite value gives a
 * zero with the xor of the signs. Division: a NaN operand, 0 / 0 and
 * inf / inf give a NaN; inf / finite and nonzero / zero give an infinity,
 * and zero / nonzero and finite / inf a zero, each with the xor of the
 * signs. Also: the word round trip is exact for every pattern.
 */

static t_bool is_nan(t_u32 hi, t_u32 lo)
{
    return ((((hi >> 20) & (t_u32)0x7FFU) == (t_u32)0x7FFU) &&
            (((hi & (t_u32)0x000FFFFFUL) | lo) != (t_u32)0U)) ? T_TRUE : T_FALSE;
}

static t_bool is_inf(t_u32 hi, t_u32 lo)
{
    return (((hi & (t_u32)0x7FFFFFFFUL) == (t_u32)0x7FF00000UL) && (lo == (t_u32)0U))
               ? T_TRUE : T_FALSE;
}

static t_bool is_zero(t_u32 hi, t_u32 lo)
{
    return (((hi & (t_u32)0x7FFFFFFFUL) == (t_u32)0U) && (lo == (t_u32)0U)) ? T_TRUE : T_FALSE;
}

static void prove_words_round_trip(void)
{
    t_u32 hi = t_nondet_u32();
    t_u32 lo = t_nondet_u32();
    t_u32 h;
    t_u32 l;
    t_f64_to_words(t_f64_from_words(hi, lo), &h, &l);
    t_assert((h == hi) && (l == lo));
}

static void prove_special(void)
{
    t_u32 ah = t_nondet_u32();
    t_u32 al = t_nondet_u32();
    t_u32 bh = t_nondet_u32();
    t_u32 bl = t_nondet_u32();
    t_u32 rh;
    t_u32 rl;
    t_u32 sign = (ah ^ bh) & (t_u32)0x80000000UL;
    t_assume((is_nan(bh, bl) == T_TRUE) || (is_inf(bh, bl) == T_TRUE) ||
             (is_zero(bh, bl) == T_TRUE));
    t_f64_to_words(t_f64_mul_ref(t_f64_from_words(ah, al), t_f64_from_words(bh, bl)), &rh, &rl);
    if ((is_nan(ah, al) == T_TRUE) || (is_nan(bh, bl) == T_TRUE) ||
        ((is_inf(bh, bl) == T_TRUE) && (is_zero(ah, al) == T_TRUE)) ||
        ((is_zero(bh, bl) == T_TRUE) && (is_inf(ah, al) == T_TRUE))) {
        t_assert(is_nan(rh, rl) == T_TRUE);
    } else if ((is_inf(bh, bl) == T_TRUE) || (is_inf(ah, al) == T_TRUE)) {
        t_assert((is_inf(rh, rl) == T_TRUE) && ((rh & (t_u32)0x80000000UL) == sign));
    } else {
        t_assert((is_zero(rh, rl) == T_TRUE) && ((rh & (t_u32)0x80000000UL) == sign));
    }
}

static void prove_special_div(void)
{
    t_u32 ah = t_nondet_u32();
    t_u32 al = t_nondet_u32();
    t_u32 bh = t_nondet_u32();
    t_u32 bl = t_nondet_u32();
    t_u32 rh;
    t_u32 rl;
    t_u32 sign = (ah ^ bh) & (t_u32)0x80000000UL;
    t_bool a_special = ((is_nan(ah, al) == T_TRUE) || (is_inf(ah, al) == T_TRUE) ||
                        (is_zero(ah, al) == T_TRUE)) ? T_TRUE : T_FALSE;
    t_bool b_special = ((is_nan(bh, bl) == T_TRUE) || (is_inf(bh, bl) == T_TRUE) ||
                        (is_zero(bh, bl) == T_TRUE)) ? T_TRUE : T_FALSE;
    t_assume((a_special == T_TRUE) || (b_special == T_TRUE));
    t_f64_to_words(t_f64_div_ref(t_f64_from_words(ah, al), t_f64_from_words(bh, bl)), &rh, &rl);
    if ((is_nan(ah, al) == T_TRUE) || (is_nan(bh, bl) == T_TRUE) ||
        ((is_zero(ah, al) == T_TRUE) && (is_zero(bh, bl) == T_TRUE)) ||
        ((is_inf(ah, al) == T_TRUE) && (is_inf(bh, bl) == T_TRUE))) {
        t_assert(is_nan(rh, rl) == T_TRUE);
    } else if ((is_inf(ah, al) == T_TRUE) || (is_zero(bh, bl) == T_TRUE)) {
        t_assert((is_inf(rh, rl) == T_TRUE) && ((rh & (t_u32)0x80000000UL) == sign));
    } else {
        t_assert((is_zero(rh, rl) == T_TRUE) && ((rh & (t_u32)0x80000000UL) == sign));
    }
}

int main(void)
{
    prove_words_round_trip();
    prove_special();
    prove_special_div();
    return 0;
}
