/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/*
 * Compensated summation (CP 6.11). The order of every operation is the one
 * documented in t_rtmath.h; change neither without the other. This file is
 * the only floating point in the slice's sources, so a program that never
 * calls t_f64_sum links none (on the DOS lanes, no x87 emulator).
 */

/* The lane width of t_f64_sum (W in t_rtmath.h). */
enum { RTM_SUM_DEFAULT_LANES = 4 };

/* The largest lane width t_f64_sum_lanes accepts. */
enum { RTM_SUM_MAX_LANES = 8 };

/* |v| without libm: -v for negative v, else v (-0.0 and NaN return as is). */
static double rtm_f64_abs(double v)
{
    return (v < 0.0) ? -v : v;
}

/*
 * One Neumaier step: add v into the running sum *s and the exact rounding
 * error of that addition into the compensation *c (step 2 in t_rtmath.h).
 */
static void rtm_neumaier_add(double *s, double *c, double v)
{
    double t = *s + v;
    if (rtm_f64_abs(*s) >= rtm_f64_abs(v)) {
        *c = *c + ((*s - t) + v);
    } else {
        *c = *c + ((v - t) + *s);
    }
    *s = t;
}

/* T_TRUE when lanes is 1, 2, 4 or 8. */
static t_bool rtm_sum_lanes_ok(t_u32 lanes)
{
    return ((lanes == (t_u32)1U) || (lanes == (t_u32)2U) || (lanes == (t_u32)4U) ||
            (lanes == (t_u32)RTM_SUM_MAX_LANES)) ? T_TRUE : T_FALSE;
}

double t_f64_sum_lanes(const double *x, t_u32 n, t_u32 lanes)
{
    double s[RTM_SUM_MAX_LANES];
    double c[RTM_SUM_MAX_LANES];
    double total_s;
    double total_c;
    t_u32 i;
    t_u32 j;
    t_bool ok = rtm_sum_lanes_ok(lanes);

    t_assert(ok);
    t_assert((x != NULL) || (n == (t_u32)0U));
    if ((ok == T_FALSE) || ((x == NULL) && (n != (t_u32)0U))) {
        return 0.0;
    }
    for (j = (t_u32)0U; j < lanes; ++j) {
        s[j] = 0.0;
        c[j] = 0.0;
    }
    /* Step 2: element i goes to lane i % lanes (lanes is a power of two). */
    for (i = (t_u32)0U; i < n; ++i) {
        j = i & (lanes - (t_u32)1U);
        rtm_neumaier_add(&s[j], &c[j], x[i]);
    }
    /* Step 3: combine the lanes in lane order. */
    total_s = s[0];
    total_c = c[0];
    for (j = (t_u32)1U; j < lanes; ++j) {
        rtm_neumaier_add(&total_s, &total_c, s[j]);
        total_c = total_c + c[j];
    }
    /* Step 4. */
    return total_s + total_c;
}

double t_f64_sum(const double *x, t_u32 n)
{
    return t_f64_sum_lanes(x, n, (t_u32)RTM_SUM_DEFAULT_LANES);
}
