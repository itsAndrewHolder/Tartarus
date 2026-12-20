/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <stdlib.h>
#include "banned.h"

static int banned_cmp(const void *a, const void *b)
{
    const t_u32 *x = (const t_u32 *)a;
    const t_u32 *y = (const t_u32 *)b;
    return (*x < *y) ? -1 : ((*x > *y) ? 1 : 0);
}

void banned_sort(t_u32 *v, t_u32 n)
{
    qsort(v, n, sizeof(t_u32), &banned_cmp);
}
