/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments and mixed declarations awaiting Tier 0 migration" */
#ifndef MC99_H
#define MC99_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C99 bounded addition helper
/* Add two bounded unsigned 32-bit integers. */
t_u32 mc99_add_bounded(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* MC99_H */
