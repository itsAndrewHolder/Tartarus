/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/*
 * Compensated summation (CP 6.11), bounds and termination part 2 of 2
 * (part 1 and the equality proof are in formal_t_rtmath_sum.c): widths 1, 2
 * and 4 for every n <= 4, under the L5 flags (--unwinding-assertions,
 * bounds and pointer checks). Element values do not affect which elements
 * are read or how often a loop runs, so they are +0.0. Each width is a
 * literal argument, so CBMC resolves every lane index to a constant.
 */
static void prove_sum_narrow(void)
{
    static const double x[4] = {0.0, 0.0, 0.0, 0.0};
    t_u32 n = t_nondet_u32() & (t_u32)7U;

    t_assume((n <= (t_u32)4U) ? T_TRUE : T_FALSE);
    (void)t_f64_sum_lanes(x, n, (t_u32)1U);
    (void)t_f64_sum_lanes(x, n, (t_u32)2U);
    (void)t_f64_sum_lanes(x, n, (t_u32)4U);
}

int main(void)
{
    prove_sum_narrow();
    return 0;
}
