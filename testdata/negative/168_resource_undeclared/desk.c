/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "desk.h"

desk_status_t desk_open(desk_t *d, t_u32 *drawer)
{
    desk_status_t st = DESK_ERR_ARG;

    if ((d != NULL) && (drawer != NULL)) {
        t_u32 i;

        st = DESK_FULL;
        for (i = 0U; (i < (t_u32)DESK_DRAWERS) && (st == DESK_FULL); ++i) {
            if ((d->used & (1U << i)) == 0U) {
                d->used |= 1U << i;
                *drawer = i;
                st = DESK_OK;
            }
        }
        t_assert(((st != DESK_OK) || (*drawer < (t_u32)DESK_DRAWERS)) ? T_TRUE : T_FALSE);
    }
    return st;
}

desk_status_t desk_close(desk_t *d, t_u32 drawer)
{
    desk_status_t st = DESK_ERR_ARG;

    if ((d != NULL) && (drawer < (t_u32)DESK_DRAWERS) && ((d->used & (1U << drawer)) != 0U)) {
        d->used &= ~(1U << drawer);
        t_assert(((d->used & (1U << drawer)) == 0U) ? T_TRUE : T_FALSE);
        st = DESK_OK;
    }
    return st;
}
