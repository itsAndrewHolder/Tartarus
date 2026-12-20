/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef D4_15_H
#define D4_15_H

#include "tartarus.h"
#include <stddef.h>

/* Call sqrt without a domain guard on the argument (violates Dir 4.15). */
double d4_15_bad_sqrt(double x);

#endif
