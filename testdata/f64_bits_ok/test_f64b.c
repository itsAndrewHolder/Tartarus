/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "f64b.h"
#include "t_f64.h"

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
 *     (3c30000000000000) only when the multiply and add are fused (since
 *     CP 6.10b the product goes through t_f64_mul, as T-L1-F64-OP requires,
 *     so no lane can fuse it);
 *   sub_mul, sub_mul_ref 0000000000000001 (CP 6.10a): the CP 6.10 x87 hazard
 *     (1+2^-30)*2^-1022 times (1-2^-30+2^-53)*2^-53 = 2^-1075 (1 + d),
 *     0 < d < 2^-53, through core/t_f64's lane target and its reference; the
 *     bare operator gives 0000000000000000 on the x87 lanes;
 *   sub_div, sub_div_ref 000a1e55149675c1 (CP 6.10b): a subnormal quotient,
 *     0027d70abe6c2ebc / 4012d942d8ac9c12, found by search, where the bare
 *     x87 operator rounds twice and gives 000a1e55149675c0.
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
    t_emit_f64_bits("sub_mul", t_f64_mul(t_f64_from_words(0x00100000UL, 0x00400000UL),
                                         t_f64_from_words(0x3C9FFFFFUL, 0xFF800001UL)));
    t_emit_f64_bits("sub_mul_ref", t_f64_mul_ref(t_f64_from_words(0x00100000UL, 0x00400000UL),
                                                 t_f64_from_words(0x3C9FFFFFUL, 0xFF800001UL)));
    t_emit_f64_bits("sub_div", t_f64_div(t_f64_from_words(0x0027D70AUL, 0xBE6C2EBCUL),
                                         t_f64_from_words(0x4012D942UL, 0xD8AC9C12UL)));
    t_emit_f64_bits("sub_div_ref", t_f64_div_ref(t_f64_from_words(0x0027D70AUL, 0xBE6C2EBCUL),
                                                 t_f64_from_words(0x4012D942UL, 0xD8AC9C12UL)));
    t_emit_f64_bits("mul_add", f64b_mul_add(x, x, f64b_mul(-1.0, f64b_add(one, h29))));
    return 0;
}
