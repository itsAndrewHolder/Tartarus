/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef D4_15_H
#define D4_15_H

#include "tartarus.h"
#include <stddef.h>

/* Divide two floats after guarding the divisor with an if statement. */
float d4_15_div_if(float a, float b);

/* Divide two floats after guarding the divisor with t_assert. */
float d4_15_div_assert(float a, float b);

/* Call sqrt only after a domain guard on the argument. */
double d4_15_sqrt(double x);

/* Convert a float to integer only inside a symmetric range test. */
t_i32 d4_15_to_int(float x);

#endif
