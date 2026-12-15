/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r21_17.h"
#include <string.h>

void r21_17_copy(t_u8 *dst, const t_u8 *src, t_u32 n)
{
    (void)memcpy(dst, src, (size_t)n);
}
