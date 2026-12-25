/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * t_f64 targets for float_eval=binary64 lanes (CP 6.10a, 6.10b): the hardware
 * evaluates each double operation in binary64 with one rounding (SSE2,
 * SPARC), so the bare operator equals the reference. Division checks its
 * precondition first (CP 8.11b, Dir 4.15; t_f64.h), so the operator only
 * divides a finite value by a finite, nonzero one.
 */

/* @tartarus-inline */
/* @tartarus-hot */
double t_f64_mul(double a, double b)
{
    return a * b;
}

/* Hot but not @tartarus-inline (CP 8.11b): it holds a t_assert, and the
 * C99/C++ export copies inline bodies raw into the consumer header, where
 * the slice-private assertion runtime is not visible (as for the t_rtmath
 * bit helpers, CP 6.3). */
/* @tartarus-hot */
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
    } else {
        t_assert(b < 0.0);
        q = a / b;
    }
    return q;
}
