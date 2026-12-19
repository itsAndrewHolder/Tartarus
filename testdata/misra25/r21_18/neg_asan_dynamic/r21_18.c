/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_18.h"
#include <string.h>

void r21_18_copy(t_u8 *to, const t_u8 *from, t_u32 count)
{
    (void)memcpy(to, from, (size_t)count);
}
