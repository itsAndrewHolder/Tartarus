/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_15.h"

int main(void)
{
    const t_u8 from[2] = { 1U, 2U };
    t_u8 to[2] = { 0U, 0U };

    r21_15_move(&to[0], &from[0], 2U);
    t_assert(to[0] == 1U);
    t_assert(to[1] == 2U);
    return ((to[0] == 1U) && (to[1] == 2U)) ? 0 : 1;
}
