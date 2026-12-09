/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef UREPR_H
#define UREPR_H

#include "tartarus.h"
#include "t_u64.h"

/* Return the low half of a (reads the field: T-L1-U64-OPAQUE). */
t_u32 urepr_member(t_u64 a);

/* Return the first 32 bits of a (pointer cast: T-L1-U64-OPAQUE). */
t_u32 urepr_cast(t_u64 a);

/* Return a + b (operator on the handle: T-L1-U64-OPAQUE). */
t_u64 urepr_op(t_u64 a, t_u64 b);

/* Return the byte size of the handle (sizeof: T-L1-U64-OPAQUE). */
t_u32 urepr_size(void);

#endif /* UREPR_H */
