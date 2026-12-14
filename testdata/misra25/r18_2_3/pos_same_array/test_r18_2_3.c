/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

int main(void)
{
    t_bool res = r18_2_3_ordered(1U, 3U);
    t_assert(res == T_TRUE);
    return (res == T_TRUE) ? 0 : 1;
}
