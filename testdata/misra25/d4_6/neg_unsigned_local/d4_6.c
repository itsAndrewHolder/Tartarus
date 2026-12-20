/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

t_u32 d4_6_read(t_u32 value)
{
    unsigned char low = (t_u8)(value & 0xFFU);
    return (t_u32)low;
}
