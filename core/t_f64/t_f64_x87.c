/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * t_f64 targets for float_eval=x87 lanes (CP 6.10a, 6.10b): Open Watcom's x87 at
 * 53-bit precision (control word 0x127F, recorded in the Dir 1.1 profile).
 * The hardware result is stored to memory; a stored result that is zero,
 * subnormal, exactly DBL_MIN, infinite or NaN takes the reference (t_f64.h
 * explains why that trigger catches every product or quotient the x87 can
 * round differently). Any other stored result is already the correctly
 * rounded binary64 result.
 */

enum { T_F64_X87_EXP_ALL = 0x7FF };

/* T_TRUE when the stored result r of an x87 operation must be recomputed by
 * the reference: zero, subnormal, exactly DBL_MIN, infinite or NaN. */
static t_bool t_f64_x87_suspect(double r)
{
    t_u32 hi;
    t_u32 lo;
    t_u32 e;
    t_f64_to_words(r, &hi, &lo);
    e = (hi >> 20) & (t_u32)T_F64_X87_EXP_ALL;
    if ((e == (t_u32)0U) || (e == (t_u32)T_F64_X87_EXP_ALL) ||
        ((e == (t_u32)1U) && ((hi & (t_u32)0x000FFFFFUL) == (t_u32)0U) && (lo == (t_u32)0U))) {
        return T_TRUE;
    }
    /* A normal result above DBL_MIN: already correctly rounded. */
    t_assert((e >= (t_u32)1U) && (e < (t_u32)T_F64_X87_EXP_ALL));
    return T_FALSE;
}

double t_f64_mul(double a, double b)
{
    double p = a * b;
    if (t_f64_x87_suspect(p) == T_TRUE) {
        return t_f64_mul_ref(a, b);
    }
    return p;
}

double t_f64_div(double a, double b)
{
    double q = 0.0;
    /* Precondition (CP 8.11b, Dir 4.15): a finite, b finite and nonzero.
     * 1.7976931348623157e308 is DBL_MAX; a NaN fails every comparison and an
     * infinity one of each pair, and b is nonzero exactly when it is above
     * or below zero (relational tests only: T-L1-FLOAT-EQ). */
    t_assert(a <= 1.7976931348623157e308);
    t_assert(a >= -1.7976931348623157e308);
    t_assert(b <= 1.7976931348623157e308);
    t_assert(b >= -1.7976931348623157e308);
    t_assert((b > 0.0) || (b < 0.0));
    if (b > 0.0) {
        q = a / b;
        if (t_f64_x87_suspect(q) == T_TRUE) {
            q = t_f64_div_ref(a, b);
        }
    } else {
        t_assert(b < 0.0);
        q = a / b;
        if (t_f64_x87_suspect(q) == T_TRUE) {
            q = t_f64_div_ref(a, b);
        }
    }
    return q;
}
