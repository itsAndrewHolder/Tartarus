/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef METER_H
#define METER_H

#include "tartarus.h"

/* What a meter may show at most. */
typedef struct meter_s {
    t_u32 limit;
} meter_t;

/* Half of v, rounded down. */
t_u32 meter_half(t_u32 v);

/* Whether v is above the limit of m; T_FALSE if m is NULL. */
t_bool meter_over(const meter_t *m, t_u32 v);

#endif /* METER_H */
