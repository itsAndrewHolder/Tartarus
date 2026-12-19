/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ORDER_H
#define ORDER_H

#include "tartarus.h"

/* A read-only view of a counter the caller owns. */
typedef struct {
    t_u32 *count;
} order_view_t;

/* Advance the counter behind the view and return it, 1 to 9. */
t_u32 order_next(const order_view_t *view);

/* Pack two numbers as first * 10 + second. */
t_u32 order_join(t_u32 first, t_u32 second);

#endif
