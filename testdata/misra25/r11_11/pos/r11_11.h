/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R11_11_H
#define R11_11_H

#include "tartarus.h"
#include <stddef.h>

/* Return the value of p when present, otherwise the fallback. */
t_u32 r11_11_read(const t_u32 *p, t_u32 fallback);

#endif
