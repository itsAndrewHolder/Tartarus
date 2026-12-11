/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "tro.h"

/*
 * CBMC proof for the CP 7.13c fixture: for every two bytes, t_tro_sum is
 * their sum, and the sum of no bytes is 0.
 */
int main(void)
{
    t_u8 pair[2];

    pair[0] = t_nondet_u8();
    pair[1] = t_nondet_u8();
    t_assert((t_tro_sum(pair, 2U) == ((t_u32)pair[0] + (t_u32)pair[1])) ? T_TRUE : T_FALSE);
    t_assert((t_tro_sum(pair, 0U) == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
