/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

int main(void)
{
    const conversions_box_t *a = conversions_box(0U);
    const conversions_box_t *b = conversions_box(1U);
    t_u32 sum = conversions_total(a) + conversions_total(b);

    t_assert(a != b);
    t_assert(sum == 30U);
    return (sum == 30U) ? 0 : 1;
}
