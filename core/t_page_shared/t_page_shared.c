/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_shared.h"

t_page_shared_status_t t_page_shared_init(t_page_shared_t *guard, t_page_space_t *space)
{
    t_page_shared_status_t result = T_PAGE_SHARED_ERR_ARG;

    if ((guard != NULL) && (space != NULL)) {
        guard->space = space;
        guard->pinned_pages = 0U;
        t_spinlock_init(&guard->lock);
        result = T_PAGE_SHARED_OK;
    }
    return result;
}

void t_page_shared_enter(t_page_shared_t *guard)
{
    t_spinlock_lock(&guard->lock);
}

t_page_shared_status_t t_page_shared_leave(t_page_shared_t *guard)
{
    const t_page_space_t *sp = guard->space;
    t_page_shared_status_t result = T_PAGE_SHARED_PIN_ACROSS_UNLOCK;
    t_u32 pinned = 0U;

    t_assert((sp != NULL) ? T_TRUE : T_FALSE);
    if (sp != NULL) {
        const t_page_entry_t *entry = sp->table;
        t_u32 left;

        /* Count pages, not pins: one nested pin is enough to refuse.
         * Reading the table counts pins taken through the plain t_page API
         * as well. */
        for (left = t_page_pages(sp); left > 0U; --left) {
            if (entry->pins != 0U) {
                ++pinned;
            }
            ++entry;
        }
    }
    guard->pinned_pages = pinned;
    if (pinned == 0U) {
        t_spinlock_status_t status = t_spinlock_unlock(&guard->lock);

        result = (status == T_SPINLOCK_OK) ? T_PAGE_SHARED_OK : T_PAGE_SHARED_NOT_LOCKED;
    }
    return result;
}
