/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "order.h"

t_u32 order_next(const order_view_t *view)
{
    t_assert(*view->count < 9U);
    *view->count = *view->count + 1U;
    t_assert(*view->count > 0U);
    return *view->count;
}

t_u32 order_join(t_u32 first, t_u32 second)
{
    t_assert(first <= 9U);
    t_assert(second <= 9U);
    return (first * 10U) + second;
}
