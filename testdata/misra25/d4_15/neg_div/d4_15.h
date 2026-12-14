/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef D4_15_H
#define D4_15_H

#include "tartarus.h"
#include <stddef.h>

/* Divide two floats without guarding the divisor (violates Dir 4.15). */
float d4_15_bad_div(float a, float b);

#endif
