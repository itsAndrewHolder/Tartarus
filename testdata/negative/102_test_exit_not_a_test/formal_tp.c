/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "tp.h"

/*
 * CBMC proof for the CP 7.13b fixture: for every a and b, t_tp_add wraps
 * modulo 2^32 and t_tp_status is 3 exactly when the sum is 5.
 */
int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32();
    t_u32 s = t_tp_add(a, b);

    t_assert((t_wrap_sub_u32(s, a) == b) ? T_TRUE : T_FALSE);
    t_assert(((t_tp_status(s) == 3U) == (s == 5U)) ? T_TRUE : T_FALSE);
    return 0;
}
