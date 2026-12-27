/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_page_status_t d4_13_read(t_page_space_t *sp, t_u32 page, const t_u32 *words, t_u32 *out)
{
    t_u32 frame = 0U;
    t_page_status_t result = t_page_pin(sp, page, T_FALSE, &frame);

    if (result != T_PAGE_OK) {
        return result;
    }
    if (words[frame] == 0U) {
        return T_PAGE_BAD_PAGE;
    }
    *out = words[frame];
    t_assert((*out != 0U) ? T_TRUE : T_FALSE);
    return t_page_unpin(sp, page);
}
