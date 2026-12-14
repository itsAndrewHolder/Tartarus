/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_15.h"

t_f64_status_t d4_15_ratio(double a, double b, double *out)
{
    /* No divisor guard: the status names an infinite or NaN quotient. */
    return t_f64_div_checked(a, b, out);
}
