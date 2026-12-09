/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "f64b.h"
#include "t_f64.h"

/* CP 6.10b: multiplication goes through t_f64_mul (T-L1-F64-OP), so every
 * product is correctly rounded on every lane; addition rounds once on
 * every current lane and stays a bare operator. */

double f64b_add(double a, double b)
{
    return a + b;
}

double f64b_mul(double a, double b)
{
    return t_f64_mul(a, b);
}

double f64b_mul_add(double a, double b, double c)
{
    double product = t_f64_mul(a, b);
    return product + c;
}

double f64b_halve(double x, t_u32 n)
{
    double r = x;
    t_u32 i;
    t_assert(n <= 2000UL);
    for (i = 0UL; i < n; ++i) {
        r = t_f64_mul(r, 0.5);
    }
    return r;
}
