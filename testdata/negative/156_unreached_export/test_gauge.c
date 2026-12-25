/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "gauge.h"

int main(void)
{
    gauge_t g;
    t_bool ok = T_TRUE;

    g.lowest = 3U;
    g.highest = 10U;
    if ((gauge_percent(7U) != 7U) || (gauge_percent(101U) != 100U)) {
        ok = T_FALSE;
    }
    if ((gauge_width(&g) != 7U) || (gauge_width(NULL) != 0U)) {
        ok = T_FALSE;
    }
    g.lowest = 11U;
    if (gauge_width(&g) != 0U) {
        ok = T_FALSE;
    }
    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}
