/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r11_4.h"

t_u32 r11_4_read(t_u32 address)
{
    t_assert(address != 0U);
    return *(const t_u32 *)address;
}
