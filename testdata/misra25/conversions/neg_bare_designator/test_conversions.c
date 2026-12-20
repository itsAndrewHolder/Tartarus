/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

int main(void)
{
    t_u32 a = conversions_apply(0U, 5U);
    t_u32 b = conversions_apply(1U, 5U);

    t_assert(a == 10U);
    t_assert(b == 15U);
    return ((a == 10U) && (b == 15U)) ? 0 : 1;
}
