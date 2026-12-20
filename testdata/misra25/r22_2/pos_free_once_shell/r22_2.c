#include "r22_2.h"
#include <stdlib.h>
#include <unistd.h>

/* The one verified place that may call the C library's allocator. */
t_u32 r22_2_run(t_u32 n)
{
    t_u32 *cell = (t_u32 *)malloc(sizeof(*cell));
    t_u32 out = n;
    if ((cell != NULL) && (getpid() > 0)) {
        *cell = n;
        out = *cell;
    }
    free(cell);
    cell = NULL;
    free(cell);
    return out;
}
