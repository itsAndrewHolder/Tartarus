/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TU_H
#define TU_H

#include "tartarus.h"

/* Exercise a struct-contained union that lacks a valid preceding tag field. */
t_u32 tu_run(t_u32 x);

#endif
