/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "safec.h"

t_u8 safec_first_byte(const void *ptr)
{
    const t_u8 *bytes = (const t_u8 *)ptr;
    t_assert(ptr != NULL);
    return bytes[0];
}
