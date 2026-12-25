/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="The _Pragma operator of C99 (CP 9.13l)" */
#ifndef HUSH_H
#define HUSH_H

#include "tartarus.h"

// C99 and later only.

/* The low eight bits of v. */
t_u8 hush_low(t_u32 v);

/* Whether character i & 3 of the text is an underscore. */
t_bool hush_is(t_u32 i);

#endif /* HUSH_H */
