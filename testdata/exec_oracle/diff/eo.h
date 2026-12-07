/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 exec_oracle fixture slice" */
#ifndef EO_H
#define EO_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C99 header
/* Add two bounded unsigned 32-bit integers. */
t_u32 eo_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* EO_H */
