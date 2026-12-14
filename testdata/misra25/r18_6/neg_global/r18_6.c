/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

static const t_u32 *g_saved = NULL;

t_u32 r18_6_bad_global(t_u32 seed)
{
    const t_u32 local_val = seed + 1U;

    t_assert(seed < 100U);
    g_saved = &local_val;
    return (g_saved != NULL) ? 1U : 0U;
}
