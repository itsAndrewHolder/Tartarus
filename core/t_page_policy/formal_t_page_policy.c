/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_policy.h"

int main(void)
{
    t_paging_state_t state = T_PAGE_POLICY_SPILL_ALLOWED;
    t_u32 flags = t_nondet_u32();

    t_assert((t_page_policy_state() == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    if (flags > (t_u32)T_PAGE_SECRET) {
        t_assert((t_page_policy_flags(&state, flags) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
        t_assert((state == T_PAGE_POLICY_SPILL_ALLOWED) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_policy_flags(&state, (t_u32)T_PAGE_SECRET) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((state == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    return 0;
}
