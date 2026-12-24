/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="negative fixture: MSan" */
#ifndef SANHOOK_H
#define SANHOOK_H

#include "tartarus.h"

/* Returns 1 for each index below 2. */
t_i32 sanhook_check(t_u32 idx);

#endif /* SANHOOK_H */
