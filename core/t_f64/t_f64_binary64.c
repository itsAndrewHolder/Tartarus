/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * t_f64 targets for float_eval=binary64 lanes (CP 6.10a, 6.10b): the hardware
 * evaluates each double operation in binary64 with one rounding (SSE2,
 * SPARC), so the bare operator equals the reference.
 */

/* @tartarus-inline */
/* @tartarus-hot */
double t_f64_mul(double a, double b)
{
    return a * b;
}

/* @tartarus-inline */
/* @tartarus-hot */
double t_f64_div(double a, double b)
{
    return a / b;
}
