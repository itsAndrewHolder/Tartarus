/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef GAUGE_H
#define GAUGE_H

#include "tartarus.h"

/* The two ends of a gauge. */
typedef struct gauge_s {
    t_u32 lowest;
    t_u32 highest;
} gauge_t;

/* v, or 100 if v is above that. */
t_u32 gauge_percent(t_u32 v);

/* The steps between the ends of g; 0 if g is NULL or its ends are swapped. */
t_u32 gauge_width(const gauge_t *g);

#endif /* GAUGE_H */
