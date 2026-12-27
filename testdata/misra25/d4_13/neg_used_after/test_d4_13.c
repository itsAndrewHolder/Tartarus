/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_page_entry_t table[1];
    t_page_space_t sp;
    static t_pool_t p;
    const t_u32 nine = 9U;
    t_u32 h = 0U;
    t_u32 got = 0U;

    t_assert(t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    t_assert(t_pool_init(&p, &sp) == T_POOL_OK);
    t_assert(t_pool_alloc(&p, &h) == T_POOL_OK);
    t_assert(t_pool_put(&p, h, &nine) == T_POOL_OK);
    t_assert(d4_13_look(&p, h, &got) == T_POOL_OK);
    t_assert(got == nine);
    return 0;
}
