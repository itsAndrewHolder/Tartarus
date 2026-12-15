/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ASSERTFIX_H
#define ASSERTFIX_H

#include "tartarus.h"

/* Return the low byte of word. */
t_u8 assertfix_low(t_u32 word);

/* Return the low byte of other, as a second value. */
t_u8 assertfix_pick(t_u32 other);

#endif
