/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "f64b.h"

double f64b_add(double a, double b)
{
    return a + b;
}

double f64b_mul(double a, double b)
{
    return a * b;
}

double f64b_mul_add(double a, double b, double c)
{
    double product = a * b;
    return product + c;
}

double f64b_halve(double x, t_u32 n)
{
    double r = x;
    t_u32 i;
    t_assert(n <= 2000UL);
    for (i = 0UL; i < n; ++i) {
        r = r * 0.5;
    }
    return r;
}
