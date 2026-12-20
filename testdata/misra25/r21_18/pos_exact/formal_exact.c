/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_18.h"

int main(void)
{
    t_u8 value = (t_u8)(nondet_uint() & 0xFFU);

    t_assert((r21_18_fill(value) == value) ? T_TRUE : T_FALSE);
    return 0;
}
