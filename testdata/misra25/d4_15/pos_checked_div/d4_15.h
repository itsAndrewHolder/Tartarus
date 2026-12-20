/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef D4_15_H
#define D4_15_H

#include "tartarus.h"
#include "t_f64.h"

/* Divide a by any b through the checked API: store the quotient in *out and
 * return its class (out must point to a writable double). */
t_f64_status_t d4_15_ratio(double a, double b, double *out);

#endif
