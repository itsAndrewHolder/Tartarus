/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "f64b.h"

/*
 * CP 6.10: every value is computed at run time through f64b.c, so each lane's
 * own float code produces it, and L4-diff-exec needs the same bits on all.
 * Expected (TestEmitF64Bits pins the printer on the host):
 *   one 3ff0000000000000, tenth 3fb999999999999a, neg_zero 8000000000000000,
 *   inf 7ff0000000000000, neg_inf fff0000000000000, min_sub 0000000000000001,
 *   nan nan, eps 3cb0000000000000,
 *   double_round 3ff0000000000001: 1 + (2^-53 + 2^-105) rounds up once in
 *     binary64; a lane that rounds to a 64-bit significand first lands on the
 *     tie 1 + 2^-53 and then rounds to even, giving 3ff0000000000000;
 *   mul_add 0000000000000000: x * x - (1 + 2^-29) with x = 1 + 2^-30 is 2^-60
 *     (3c30000000000000) only when the multiply and add are fused.
 */
int main(void)
{
    double one = f64b_add(0.5, 0.5);
    double zero = f64b_add(0.5, -0.5);
    double inf = f64b_mul(1.0e308, 10.0);
    double h52 = f64b_halve(one, 52UL);
    double h53 = f64b_halve(one, 53UL);
    double h29 = f64b_halve(one, 29UL);
    double h30 = f64b_halve(one, 30UL);
    double x = f64b_add(one, h30);

    t_emit_f64_bits("one", one);
    t_emit_f64_bits("tenth", f64b_mul(0.1, one));
    t_emit_f64_bits("neg_zero", f64b_mul(-1.0, zero));
    t_emit_f64_bits("inf", inf);
    t_emit_f64_bits("neg_inf", f64b_mul(-1.0, inf));
    t_emit_f64_bits("min_sub", f64b_halve(one, 1074UL));
    t_emit_f64_bits("nan", f64b_add(inf, f64b_mul(-1.0, inf)));
    t_emit_f64_bits("eps", h52);
    t_emit_f64_bits("double_round", f64b_add(one, f64b_mul(h53, f64b_add(one, h52))));
    t_emit_f64_bits("mul_add", f64b_mul_add(x, x, f64b_mul(-1.0, f64b_add(one, h29))));
    return 0;
}
