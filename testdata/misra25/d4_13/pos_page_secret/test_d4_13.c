/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_page_entry_t table[1];
    t_u32 data[1] = { 0U };

    t_assert(d4_13_seal(table, data, 5U) == T_PAGE_OK);
    t_assert((data[0] == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
