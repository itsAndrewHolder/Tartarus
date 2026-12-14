/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_6_H
#define R18_6_H

#include "tartarus.h"
#include <stddef.h>

/* Fill caller-supplied storage and return a pointer into it (compliant with Rule 18.6). */
const t_u32 *r18_6_fill_caller(t_u32 *buf, t_u32 len, t_u32 seed, const t_u32 **out_last);

#endif
