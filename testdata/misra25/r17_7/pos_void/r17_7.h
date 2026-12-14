/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R17_7_H
#define R17_7_H

#include "tartarus.h"
#include <stddef.h>

/* Update *out using a void helper and an explicitly cast non-void call. */
t_u32 r17_7_run(t_u32 *out, t_u32 x);

#endif
