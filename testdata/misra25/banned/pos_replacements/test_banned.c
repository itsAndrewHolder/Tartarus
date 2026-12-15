/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "banned.h"

int main(void)
{
    t_u32 keys[3];
    t_u32 perm[3];
    t_u8 x[2];
    t_u8 y[2];
    t_bool hello = T_FALSE;
    keys[0] = 3U;
    keys[1] = 1U;
    keys[2] = 2U;
    x[0] = 1U;
    x[1] = 2U;
    y[0] = 1U;
    y[1] = 2U;
    t_assert(banned_order(keys, perm) == T_TRUE);
    t_assert(perm[0] == 1U);
    t_assert(banned_is_hello("hello", &hello) == T_STR_OK);
    t_assert(hello == T_TRUE);
    t_assert(banned_same_bytes(x, y, 2U) == T_TRUE);
    return (perm[0] == 1U) ? 0 : 1;
}
