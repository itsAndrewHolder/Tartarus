/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_policy.h"

int main(void)
{
    t_paging_state_t state;

    /* Before init: the state answers, and so does a caller that degrades it. */
    t_assert((t_page_policy_state() == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_page_policy_degrade();
    t_assert((t_page_policy_state() == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_init() == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_state() == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_probe(&state) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((state == t_page_policy_state()) ? T_TRUE : T_FALSE);
    t_page_policy_degrade();
    t_assert((t_page_policy_state() == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_flags(&state, (t_u32)T_PAGE_SECRET) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((state == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_state() == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_page_policy_destroy();
    t_assert((t_page_policy_state() == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_emit_u32("policy", 1U);
    return 0;
}
