/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "pick.h"

static t_bool two_is(t_u32 i, t_bool want, t_u32 first, t_u32 second)
{
    pick_pair_t got = { 0U, 0U };

    if (pick_two(i, &got) != want) {
        return T_FALSE;
    }
    return ((got.first == first) && (got.second == second)) ? T_TRUE : T_FALSE;
}

int main(void)
{
    static const t_u32 at[3] = { 0U, 15U, 99U };
    pick_pair_t near = { 1U, 9U };
    pick_pair_t far = { 16U, 9U };
    t_bool ok = T_TRUE;

    if ((pick_at(3U) != 5U) || (pick_at(16U) != 0U) || (pick_known(15U) != 47U)) {
        ok = T_FALSE;
    }
    if (pick_last() != 47U) {
        ok = T_FALSE;
    }
    if ((pick_either(near) != 2U) || (pick_either(far) != 23U) || (pick_sum(at, 3U) != 48U)) {
        ok = T_FALSE;
    }
    if ((two_is(14U, T_TRUE, 43U, 47U) == T_FALSE) || (two_is(15U, T_FALSE, 0U, 0U) == T_FALSE)) {
        ok = T_FALSE;
    }
    if ((pick_two(0U, NULL) != T_FALSE) || (pick_sum(NULL, 3U) != 0U)) {
        ok = T_FALSE;
    }
    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}
