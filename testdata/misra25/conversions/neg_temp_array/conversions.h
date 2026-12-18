/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CONVERSIONS_H
#define CONVERSIONS_H

#include "tartarus.h"

/* Four bytes returned by value. */
typedef struct conversions_quad_s {
    t_u8 bytes[4];
} conversions_quad_t;

/* Four copies of seed. */
conversions_quad_t conversions_quad(t_u8 seed);

/* The third byte of conversions_quad(seed). */
t_u8 conversions_third(t_u8 seed);

#endif
