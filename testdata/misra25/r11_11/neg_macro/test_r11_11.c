/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r11_11.h"

int main(void)
{
    const t_u32 x = 7U;
    t_u32 v = r11_11_read(&x, 5U);
    t_assert(v == 7U);
    return (v == 7U) ? 0 : 1;
}
