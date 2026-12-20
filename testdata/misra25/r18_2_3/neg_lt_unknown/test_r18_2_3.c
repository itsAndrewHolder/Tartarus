/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

int main(void)
{
    const t_u32 buf[2] = {1U, 2U};
    t_bool res = r18_2_3_lt(&buf[0], &buf[1]);
    t_assert(res == T_TRUE);
    return (res == T_TRUE) ? 0 : 1;
}
