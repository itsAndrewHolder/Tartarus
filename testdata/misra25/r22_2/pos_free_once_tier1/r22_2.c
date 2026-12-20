/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Release memory outside Tier 0" */
#include "r22_2.h"
#include <stdlib.h>

t_u64n r22_2_run(t_u64n n)
{
    /* SAFETY: malloc returns storage aligned for any object. */
    t_u64n *cell = (t_u64n *)malloc(sizeof(*cell));
    t_u64n out = (t_u64n)0UL;
    if (cell != NULL) {
        *cell = n;
        out = *cell;
    }
    free(cell);
    cell = NULL;
    free(cell);
    t_assert(out <= n);
    return out;
}
