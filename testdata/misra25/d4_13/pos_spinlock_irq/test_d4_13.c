/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_u32 left = 1U;

    t_assert(d4_13_take(&left));
    t_assert((left == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
