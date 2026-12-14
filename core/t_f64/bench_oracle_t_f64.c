/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * Bench oracle for core/t_f64 (CP 8.11b): the reference twin behind the
 * lane targets' names. The bench links bench_t_f64.c once against the lane
 * target (t_f64_binary64.c on x86_64) and once against this file plus
 * t_f64_ref.c, so L4-bench compares t_f64_div with t_f64_div_ref.
 */

double t_f64_mul(double a, double b)
{
    return t_f64_mul_ref(a, b);
}

double t_f64_div(double a, double b)
{
    return t_f64_div_ref(a, b);
}
