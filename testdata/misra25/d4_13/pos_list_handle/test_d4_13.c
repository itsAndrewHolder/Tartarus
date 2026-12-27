/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_page_entry_t table[1];
    t_page_space_t sp;
    static t_list_t l;
    const t_u32 nine = 9U;
    t_u32 h = 0U;
    t_bool found = T_FALSE;

    t_assert(t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    t_assert(t_list_init(&l, &sp) == T_LIST_OK);
    t_assert(t_list_push_back(&l, &nine, &h) == T_LIST_OK);
    t_assert(d4_13_has(&l, h, 9U, &found) == T_LIST_OK);
    t_assert(found);
    return 0;
}
