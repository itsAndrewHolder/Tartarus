/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_18.h"
#include <string.h>

t_u8 r21_18_fill(t_u8 value)
{
    t_u8 dst[4];
    (void)memset(dst, value, sizeof(dst) + 1U);
    return dst[0];
}
