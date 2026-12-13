/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

t_page_status_t t_page_release(t_page_space_t *sp)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if (t_page_pages(sp) > 0U) {
        t_u32 i;

        st = T_PAGE_OK;
        for (i = 0U; i < sp->n_pages; ++i) {
            if (sp->table[i].pins != 0U) {
                st = T_PAGE_NO_VICTIM;
            }
        }
        if (st == T_PAGE_OK) {
            t_assert((i == sp->n_pages) ? T_TRUE : T_FALSE);
            if (sp->secret != NULL) {
                t_secure_zero_u32(sp->secret, sp->words);
            }
            sp->table = NULL;
        }
    }
    return st;
}

