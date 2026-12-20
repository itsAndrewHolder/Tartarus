/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_2_3_H
#define R18_2_3_H

#include "tartarus.h"
#include <stddef.h>

/* Order-compare two parameter pointers of unknown provenance. */
t_bool r18_2_3_lt(const t_u32 *a, const t_u32 *b);

#endif
