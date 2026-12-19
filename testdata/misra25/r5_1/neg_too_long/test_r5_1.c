/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r5_1.h"

int main(void)
{
    const t_u32 x = 7U;
    t_u32 v = r5_1_read_current_sample_numbers(x);
    t_assert(v == 7U);
    return (v == 7U) ? 0 : 1;
}
