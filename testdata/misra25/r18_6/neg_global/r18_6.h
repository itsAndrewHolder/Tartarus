/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_6_H
#define R18_6_H

#include "tartarus.h"
#include <stddef.h>

/* Store an automatic object's address into a file-scope pointer (violates Rule 18.6). */
t_u32 r18_6_bad_global(t_u32 seed);

#endif
