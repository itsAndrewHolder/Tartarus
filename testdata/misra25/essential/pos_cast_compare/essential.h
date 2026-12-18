/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ESSENTIAL_H
#define ESSENTIAL_H

#include "tartarus.h"

/* Colours a byte can name. */
typedef enum { ESSENTIAL_RED = 0, ESSENTIAL_GREEN = 1, ESSENTIAL_BLUE = 2 } essential_color_t;

/* Count 1 when a equals b, else 0. */
t_u32 essential_count(t_u32 a, t_u32 b);

/* Map a byte onto a colour (the byte modulo 3). */
essential_color_t essential_color(t_u8 raw);

#endif
