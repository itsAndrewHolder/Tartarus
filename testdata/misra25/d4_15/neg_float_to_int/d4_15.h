/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef D4_15_H
#define D4_15_H

#include "tartarus.h"
#include <stddef.h>

/* Convert a float to integer with no range test (violates Dir 4.15). */
t_i32 d4_15_bad_trunc(double x);

#endif
