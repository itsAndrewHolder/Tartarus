/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r22_2.h"
#include <stdlib.h>

t_u32 r22_2_run(t_u32 n)
{
    t_u32 *cell = (t_u32 *)malloc(sizeof(*cell));
    t_u32 out = n;
    if (cell != NULL) {
        *cell = n;
        out = *cell;
    }
    free(cell);
    return out;
}
