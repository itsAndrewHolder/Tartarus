/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#ifndef C11MORE_H
#define C11MORE_H

#include "tartarus.h"

// C11 only.

/* Uses each object once and returns a sum of what it read. */
t_u32 c11more_run(t_u32 v);

#endif /* C11MORE_H */
