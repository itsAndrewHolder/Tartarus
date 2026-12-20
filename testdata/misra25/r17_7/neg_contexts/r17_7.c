/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"
#define CALL_STEP(v) r17_7_step_c(v)

static t_u32 r17_7_step_a(t_u32 x) { t_assert(x <= 1000U); return x + 1U; }
static t_u32 r17_7_step_b(t_u32 x) { t_assert(x <= 1000U); return x + 2U; }
static t_u32 r17_7_step_c(t_u32 x) { t_assert(x <= 1000U); return x + 3U; }

t_u32 r17_7_run(t_u32 x)
{
    t_u32 i;
    t_u32 y;
    t_assert(x <= 1000U);
    y = (r17_7_step_a(x), x + 1U);
    for (i = 0U; i < 2U; r17_7_step_b(i)) {
        i = i + 1U;
    }
    CALL_STEP(x);
    return y + i;
}
