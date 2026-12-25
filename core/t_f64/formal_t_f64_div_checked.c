/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * CBMC proof of t_f64_div_checked (CP 9.13m), on every backend. For normal
 * numbers with free signs and exponents it stores the bits of the reference
 * t_f64_div_ref and names their class. The divisor is a power of two and the
 * dividend has four free fraction bits, so exact quotients, ties among the
 * subnormal results and overflow all occur; formal_t_f64_div_lane.c has other
 * significands, and names what the prover does not show of an x87. Written-out
 * pairs cover each special case: a NaN, 0 / 0, infinities and a zero divisor.
 * Without an out object the call is refused. That the reference is right for
 * every special operand is proved in formal_t_f64_special.c.
 */

/* Written-out pairs. */
enum { ROWS = 11 };

/* A pair, the quotient's words and its class. */
typedef struct row_s {
    t_u32 a_hi;
    t_u32 a_lo;
    t_u32 b_hi;
    t_u32 b_lo;
    t_u32 q_hi;
    t_u32 q_lo;
    t_f64_status_t st;
} row_t;

/* The high word of a normal number: any sign, any exponent, fraction frac. */
static t_u32 normal_hi(t_u32 frac)
{
    t_u32 bits = t_nondet_u32();
    t_u32 field = bits & (t_u32)0x7FFU;

    if ((field == (t_u32)0U) || (field == (t_u32)0x7FFU)) {
        field = (t_u32)1U;
    }
    return (bits & (t_u32)0x80000000UL) | (field << 20U) | frac;
}

static void prove_normal(void)
{
    t_u32 top = (t_nondet_u32() & (t_u32)0xFU) << 16U;
    t_u32 ah = normal_hi(top);
    t_u32 bh = normal_hi((t_u32)0U);
    double a = t_f64_from_words(ah, (t_u32)3U);
    double b = t_f64_from_words(bh, (t_u32)0U);
    double q = 1.0;
    t_f64_status_t st = t_f64_div_checked(a, b, &q);
    t_u32 qh = (t_u32)0U;
    t_u32 ql = (t_u32)0U;
    t_u32 rh = (t_u32)0U;
    t_u32 rl = (t_u32)0U;

    t_f64_to_words(q, &qh, &ql);
    t_f64_to_words(t_f64_div_ref(a, b), &rh, &rl);
    t_assert(((qh == rh) && (ql == rl)) ? T_TRUE : T_FALSE);
    if ((rh & (t_u32)0x7FFFFFFFUL) < (t_u32)0x7FF00000UL) {
        t_assert((st == T_F64_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_F64_INF) ? T_TRUE : T_FALSE);
    }
}

static void prove_rows(void)
{
    static const row_t rows[ROWS] = {
        /* NaN / 1, 1 / NaN, 0 / 0 and infinity / -infinity: the quiet NaN. */
        { (t_u32)0x7FF00000UL, (t_u32)1U, (t_u32)0x3FF00000UL, (t_u32)0U,
          (t_u32)0x7FF80000UL, (t_u32)0U, T_F64_NAN },
        { (t_u32)0x3FF00000UL, (t_u32)0U, (t_u32)0xFFF00000UL, (t_u32)1U,
          (t_u32)0x7FF80000UL, (t_u32)0U, T_F64_NAN },
        { (t_u32)0U, (t_u32)0U, (t_u32)0U, (t_u32)0U,
          (t_u32)0x7FF80000UL, (t_u32)0U, T_F64_NAN },
        { (t_u32)0x7FF00000UL, (t_u32)0U, (t_u32)0xFFF00000UL, (t_u32)0U,
          (t_u32)0x7FF80000UL, (t_u32)0U, T_F64_NAN },
        /* 1 / 0, 1 / -0 and -infinity / 2: a signed infinity. */
        { (t_u32)0x3FF00000UL, (t_u32)0U, (t_u32)0U, (t_u32)0U,
          (t_u32)0x7FF00000UL, (t_u32)0U, T_F64_INF },
        { (t_u32)0x3FF00000UL, (t_u32)0U, (t_u32)0x80000000UL, (t_u32)0U,
          (t_u32)0xFFF00000UL, (t_u32)0U, T_F64_INF },
        { (t_u32)0xFFF00000UL, (t_u32)0U, (t_u32)0x40000000UL, (t_u32)0U,
          (t_u32)0xFFF00000UL, (t_u32)0U, T_F64_INF },
        /* 0 / -3 and -1 / infinity: a signed zero, which is a finite quotient. */
        { (t_u32)0U, (t_u32)0U, (t_u32)0xC0080000UL, (t_u32)0U,
          (t_u32)0x80000000UL, (t_u32)0U, T_F64_OK },
        { (t_u32)0xBFF00000UL, (t_u32)0U, (t_u32)0x7FF00000UL, (t_u32)0U,
          (t_u32)0x80000000UL, (t_u32)0U, T_F64_OK },
        /* 1 / 3, and the largest number / 0.5: an infinity by overflow. */
        { (t_u32)0x3FF00000UL, (t_u32)0U, (t_u32)0x40080000UL, (t_u32)0U,
          (t_u32)0x3FD55555UL, (t_u32)0x55555555UL, T_F64_OK },
        { (t_u32)0x7FEFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x3FE00000UL, (t_u32)0U,
          (t_u32)0x7FF00000UL, (t_u32)0U, T_F64_INF }
    };
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)ROWS; ++i) {
        const row_t *row = &rows[i];
        double a = t_f64_from_words(row->a_hi, row->a_lo);
        double b = t_f64_from_words(row->b_hi, row->b_lo);
        double q = 1.0;
        t_u32 qh = (t_u32)0U;
        t_u32 ql = (t_u32)0U;

        t_assert((t_f64_div_checked(a, b, &q) == row->st) ? T_TRUE : T_FALSE);
        t_f64_to_words(q, &qh, &ql);
        t_assert((qh == row->q_hi) ? T_TRUE : T_FALSE);
        t_assert((ql == row->q_lo) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_normal();
    prove_rows();
    /* No out object: refused for ordinary and for special operands. */
    t_assert((t_f64_div_checked(1.0, 2.0, NULL) == T_F64_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_f64_div_checked(1.0, 0.0, NULL) == T_F64_ERR_ARG) ? T_TRUE : T_FALSE);
    return 0;
}
