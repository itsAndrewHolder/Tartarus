/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Release memory outside Tier 0" */
#include "r22_2.h"
#include <stdlib.h>

struct holder {
    t_u64n *cell;
};

static void r22_2_drop(const struct holder *h)
{
    free(h->cell);
}

t_u64n r22_2_run(t_u64n n)
{
    t_u64n local = n;
    struct holder h;
    h.cell = &local;
    r22_2_drop(&h);
    return local;
}
