/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r19_1.h"

void r19_1_copy(t_u8 *data)
{
    (void)memmove(&data[1], &data[0], 4U);
}
