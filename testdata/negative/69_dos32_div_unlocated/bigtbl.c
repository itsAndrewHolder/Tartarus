/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "bigtbl.h"

struct bigtbl_store_s {
    t_u8 head[32000];
    t_u8 mid[32000];
    t_u8 tail[2000];
};

static const struct bigtbl_store_s g_big_table = { {0}, {0}, {0} };

t_u8 bigtbl_get(t_u32 idx)
{
    if (idx < 32000UL) {
        return (t_u8)(g_big_table.head[idx] + 3U);
    }
    if (idx < 64000UL) {
        return (t_u8)(g_big_table.mid[idx - 32000UL] + 5U);
    }
    return (t_u8)(g_big_table.tail[0] + 7U);
}

t_u32 bigtbl_sum(t_u32 count)
{
    t_u32 i;
    t_u32 acc = 0U;

    t_assert(count <= 8U);
    for (i = 0U; i < count; ++i) {
        acc = acc + (t_u32)g_big_table.head[i] + (i + 1U);
    }
    return acc;
}

t_u32 bigtbl_ratio(t_u32 den)
{
    t_u32 v = (t_u32)g_big_table.head[0] + 100U;
    t_assert(v >= 100U);
    return v / den;
}
