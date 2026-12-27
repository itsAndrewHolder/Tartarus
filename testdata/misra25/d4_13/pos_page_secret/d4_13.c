/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_page_status_t d4_13_seal(t_page_entry_t *table, t_u32 *data, t_u32 seed)
{
    t_page_space_t sp;
    t_u32 frame = 0U;
    t_page_status_t result = t_page_secret_init(&sp, 1U, table, NULL, data, 1U);

    if (result == T_PAGE_OK) {
        t_page_status_t wiped;

        result = t_page_pin(&sp, 0U, T_TRUE, &frame);
        if (result == T_PAGE_OK) {
            data[0] = seed;
            result = t_page_unpin(&sp, 0U);
        }
        wiped = t_page_release(&sp);
        t_assert(((wiped != T_PAGE_OK) || (data[0] == 0U)) ? T_TRUE : T_FALSE);
        if (result == T_PAGE_OK) {
            result = wiped;
        }
    }
    return result;
}
