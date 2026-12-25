/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "gauge.h"

t_u32 gauge_percent(t_u32 v)
{
    return (v > 100U) ? 100U : v;
}

t_u32 gauge_width(const gauge_t *g)
{
    if ((g == NULL) || (g->highest < g->lowest)) {
        return 0U;
    }
    return g->highest - g->lowest;
}
