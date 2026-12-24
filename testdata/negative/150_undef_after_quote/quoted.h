/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=a line comment, which C89 lacks */
#ifndef QUOTED_H
#define QUOTED_H

#include "tartarus.h"

// Line comments are what makes this fixture C99.

/* The character at place i, 0 to 2, of the mark that opens a comment. */
t_u32 t_quoted_at(t_u32 i);

#endif
