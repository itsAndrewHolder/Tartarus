/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "pick.h"

static const t_u32 pick_table[PICK_COUNT] = {
    1U, 2U, 3U, 5U, 7U, 11U, 13U, 17U,
    19U, 23U, 29U, 31U, 37U, 41U, 43U, 47U
};

t_u32 pick_at(t_u32 i)
{
    return (i < (t_u32)PICK_COUNT) ? pick_table[i] : 0U;
}

t_u32 pick_known(t_u32 i)
{
    t_assert(i < (t_u32)PICK_COUNT);
    return pick_table[i];
}

t_u32 pick_last(void)
{
    return pick_table[PICK_COUNT - 1];
}

t_u32 pick_either(pick_pair_t p)
{
    return (p.first < (t_u32)PICK_COUNT) ? pick_table[p.first] : pick_at(p.second);
}

t_bool pick_two(t_u32 i, pick_pair_t *out)
{
    if ((out == NULL) || (i >= ((t_u32)PICK_COUNT - 1U))) {
        return T_FALSE;
    }
    out->first = pick_table[i];
    out->second = pick_table[i + 1U];
    return T_TRUE;
}

t_u32 pick_sum(const t_u32 *at, t_u32 n)
{
    t_u32 k;
    t_u32 sum = 0U;

    t_assert(n <= (t_u32)PICK_COUNT);
    if (at == NULL) {
        return 0U;
    }
    for (k = 0U; k < n; ++k) {
        sum += pick_at(at[k]);
    }
    return sum;
}
