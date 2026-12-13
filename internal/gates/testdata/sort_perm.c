#include "t_sort.h"

int main(void)
{
    const t_u32 keys[] = { 0xFFFFFFFFU, 42U, 0U, 42U, 0x80000000U, 0U, 1U };
    const t_u32 want[] = { 2U, 5U, 6U, 1U, 3U, 4U, 0U };
    t_u32 perm[7];
    t_u32 i;

    t_assert(t_sort_perm_u32(NULL, NULL, 0U));
    t_assert(!t_sort_perm_u32(keys, NULL, 7U));
    t_assert(t_sort_perm_u32(keys, perm, 7U));
    for (i = 0U; i < 7U; ++i) {
        t_assert(perm[i] == want[i]);
    }
    return 0;
}
