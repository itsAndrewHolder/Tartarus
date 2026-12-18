/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef R21_15_H
#define R21_15_H

#include "tartarus.h"
#include <stddef.h>

/* Copy n bytes between two buffers that do not overlap; n is below 1000. */
void r21_15_move(void *to, const void *from, t_u32 n);

#endif
