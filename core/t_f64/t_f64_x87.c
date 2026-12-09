/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * t_f64 target for float_eval=x87 lanes (CP 6.10a): Open Watcom's x87 at
 * 53-bit precision (control word 0x127F, recorded in the Dir 1.1 profile).
 * The hardware product is stored to memory; a stored product that is zero,
 * subnormal, exactly DBL_MIN, infinite or NaN takes the reference (t_f64.h
 * explains why that trigger catches every product the x87 can round
 * differently). Any other stored product is already the correctly rounded
 * binary64 result.
 */

enum { T_F64_X87_EXP_ALL = 0x7FF };

double t_f64_mul(double a, double b)
{
    double p = a * b;
    t_u32 hi;
    t_u32 lo;
    t_u32 e;
    t_f64_to_words(p, &hi, &lo);
    e = (hi >> 20) & (t_u32)T_F64_X87_EXP_ALL;
    if ((e == (t_u32)0U) || (e == (t_u32)T_F64_X87_EXP_ALL) ||
        ((e == (t_u32)1U) && ((hi & (t_u32)0x000FFFFFUL) == (t_u32)0U) && (lo == (t_u32)0U))) {
        return t_f64_mul_ref(a, b);
    }
    /* A normal product above DBL_MIN: already correctly rounded. */
    t_assert((e >= (t_u32)1U) && (e < (t_u32)T_F64_X87_EXP_ALL));
    return p;
}
