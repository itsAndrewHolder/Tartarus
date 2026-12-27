/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "desk.h"

int main(void)
{
    desk_t d = { 0U };
    t_u32 first = 9U;
    t_u32 other = 9U;
    t_u32 i;

    t_assert(desk_open(&d, &first) == DESK_OK);
    t_assert(first == 0U);
    for (i = 1U; i < (t_u32)DESK_DRAWERS; ++i) {
        t_assert(desk_open(&d, &other) == DESK_OK);
        t_assert(other == i);
    }
    t_assert(desk_open(&d, &other) == DESK_FULL);
    t_assert(desk_close(&d, first) == DESK_OK);
    t_assert(desk_close(&d, first) == DESK_ERR_ARG);
    t_assert(desk_close(&d, (t_u32)DESK_DRAWERS) == DESK_ERR_ARG);
    t_assert(desk_close(NULL, 0U) == DESK_ERR_ARG);
    t_assert(desk_open(NULL, &other) == DESK_ERR_ARG);
    t_assert(desk_open(&d, NULL) == DESK_ERR_ARG);
    t_assert(desk_open(&d, &other) == DESK_OK);
    t_assert(other == first);
    return 0;
}
