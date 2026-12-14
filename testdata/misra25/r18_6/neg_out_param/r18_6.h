/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_6_H
#define R18_6_H

#include "tartarus.h"
#include <stddef.h>

/* Store an automatic object's address through an output parameter (violates Rule 18.6). */
void r18_6_bad_out(const t_u32 **out);

#endif
