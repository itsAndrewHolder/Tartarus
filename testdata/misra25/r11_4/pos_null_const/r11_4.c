/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r11_4.h"

t_u32 r11_4_read(const t_u32 *p)
{
    t_u32 value = 0U;
    t_assert(p != NULL);
    if (p != NULL) {
        value = *p;
    }
    return value;
}
