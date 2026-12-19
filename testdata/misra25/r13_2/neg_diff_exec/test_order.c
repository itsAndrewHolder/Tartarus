/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "order.h"

/* order_next() takes a pointer to const and changes the counter in order.c, so
 * no source file shows the conflict. gcc runs the right argument first (21),
 * clang the left one (12). */
int main(void)
{
    t_u32 count = 0U;
    order_view_t view;
    t_u32 pair = 0U;

    view.count = &count;
    pair = order_join(order_next(&view), order_next(&view));
    t_emit_u32("order_pair", pair);
    t_assert(pair >= 12U);
    t_assert(pair <= 21U);
    return (pair >= 12U) ? 0 : 1;
}
