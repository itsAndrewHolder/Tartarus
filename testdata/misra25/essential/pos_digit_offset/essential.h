/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ESSENTIAL_H
#define ESSENTIAL_H

#include "tartarus.h"

/* Return the value of a hex digit (either case), or -1. */
t_i32 essential_hex_value(char c);

/* Return the character two places after c. */
char essential_next(char c);

#endif
