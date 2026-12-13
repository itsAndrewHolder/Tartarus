/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"

/* A distinct tag on every record detects even duplicate-key losses. */
int main(void)
{
    t_sort_key_t key = { 0U, T_SORT_U8, 0U, T_SORT_ASC };
    t_u8 records[12];
    t_u8 scratch[6];
    t_u8 original[6];
    t_bool seen[6] = { T_FALSE, T_FALSE, T_FALSE, T_FALSE, T_FALSE, T_FALSE };
    t_u32 count = t_nondet_u32() & 7U;
    t_u8 needle = t_nondet_u8();
    t_u32 pos = 0U;
    t_u32 i;

    if (count <= 6U) {
        for (i = 0U; i < count; ++i) {
            original[i] = t_nondet_u8();
            records[2U * i] = original[i];
            records[(2U * i) + 1U] = (t_u8)i;
        }
        t_assert(t_sort_records(records, count, 2U, key, scratch, (count / 2U) * 2U));
        t_assert(t_sort_is_sorted(records, count, 2U, key));
        t_assert(t_sort_search(records, count, 2U, key, &needle, &pos));
        t_assert(pos <= count);
        for (i = 0U; i < count; ++i) {
            t_u8 v = records[2U * i];
            t_u32 tag = records[(2U * i) + 1U];
            t_assert(tag < count);
            t_assert(!seen[tag]);
            seen[tag] = T_TRUE;
            t_assert(v == original[tag]);
            t_assert((i < pos) == (v < needle));
            if (i > 0U) {
                t_assert(records[(2U * i) - 2U] <= v);
                if (records[(2U * i) - 2U] == v) {
                    t_assert(records[(2U * i) - 1U] < tag);
                }
            }
        }
    }
    return 0;
}
