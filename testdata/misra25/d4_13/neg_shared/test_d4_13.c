/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_page_entry_t table[1];
    t_page_space_t sp;
    t_page_shared_t guard;

    t_assert(t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    t_assert(t_page_shared_init(&guard, &sp) == T_PAGE_SHARED_OK);
    t_assert(d4_13_touch(&guard, &sp));
    return 0;
}
