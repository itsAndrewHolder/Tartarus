/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CONVERSIONS_H
#define CONVERSIONS_H

#include "tartarus.h"

/* A fixed total, defined only inside the slice. */
typedef struct conversions_box_s conversions_box_t;

/* Box k (even: total 10, odd: total 20). */
const conversions_box_t *conversions_box(t_u32 k);

/* The box's total; box is not NULL. */
t_u32 conversions_total(const conversions_box_t *box);

#endif
