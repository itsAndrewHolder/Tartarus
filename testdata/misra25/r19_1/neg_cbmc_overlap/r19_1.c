/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r19_1.h"

void r19_1_copy(t_u8 *to, const t_u8 *from)
{
    (void)memcpy(to, from, 4U);
}
