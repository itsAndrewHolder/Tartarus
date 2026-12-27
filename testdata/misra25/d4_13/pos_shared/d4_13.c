/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_bool d4_13_touch(t_page_shared_t *guard, t_page_space_t *space)
{
    t_bool done;

    t_page_shared_enter(guard);
    done = (t_page_epoch_bump(space) == T_PAGE_OK) ? T_TRUE : T_FALSE;
    t_assert((t_page_shared_leave(guard) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    return done;
}
