/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=claims to need C99 but is plain C89 */
#ifndef NP_H
#define NP_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Returns a + b modulo 2^32. */
t_u32 t_np_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* NP_H */
