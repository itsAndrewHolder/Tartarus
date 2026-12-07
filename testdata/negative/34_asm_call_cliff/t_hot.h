/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="64-bit division fixture" */
#ifndef T_HOT_H
#define T_HOT_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Returns a divided by nonzero b. */
unsigned long long t_hot_div(unsigned long long a, unsigned long long b);

#ifdef __cplusplus
}
#endif

#endif /* T_HOT_H */
