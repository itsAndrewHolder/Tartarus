/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_policy.h"

t_u32 t_page_policy_fuzz(t_u32 flags);

t_u32 t_page_policy_fuzz(t_u32 flags)
{
    t_paging_state_t state = T_PAGE_POLICY_SPILL_ALLOWED;
    t_page_status_t st = t_page_policy_flags(&state, flags | 1U);

    if ((flags | 1U) == 1U) {
        t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((state == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
        t_assert((state == T_PAGE_POLICY_SPILL_ALLOWED) ? T_TRUE : T_FALSE);
    }
    return 0U;
}
