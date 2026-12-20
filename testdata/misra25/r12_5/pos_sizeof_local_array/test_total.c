/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "total.h"

int main(void)
{
    const t_u32 once = total_of(1U);
    const t_u32 twice = total_of(2U);

    t_assert(once == 10U);
    t_assert(twice == 20U);
    return ((once == 10U) && (twice == 20U)) ? 0 : 1;
}
