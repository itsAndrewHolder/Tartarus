/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#ifndef F64B_H
#define F64B_H

#include "tartarus.h"

/* a + b in double, out of line so the compiler cannot fold it (CP 6.10). */
double f64b_add(double a, double b);

/* a * b in double, out of line. */
double f64b_mul(double a, double b);

/* a * b + c: two roundings unless the lane fuses them (CP 6.10 forbids it). */
double f64b_mul_add(double a, double b, double c);

/* x halved n times (each step exact while the result stays representable). */
double f64b_halve(double x, t_u32 n);

#endif /* F64B_H */
