/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_6_H
#define R18_6_H

#include "tartarus.h"
#include <stddef.h>

/* Sum a local array through a local pointer and callee without escaping its address. */
t_u32 r18_6_local_sum(t_u32 base);

#endif
