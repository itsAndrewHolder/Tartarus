/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_page_status_t d4_13_read(t_page_space_t *sp, t_u32 page, const t_u32 *words, t_u32 *out)
{
    t_u32 frame = 0U;
    t_page_status_t result = t_page_pin(sp, page, T_FALSE, &frame);

    if (result == T_PAGE_OK) {
        *out = words[frame];
        result = t_page_unpin(sp, page);
        t_assert((result == T_PAGE_OK) ? T_TRUE : T_FALSE);
        if (*out == 0U) {
            result = T_PAGE_BAD_PAGE;
        }
    }
    return result;
}
