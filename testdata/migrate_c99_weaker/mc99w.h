/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="Attempting to downgrade a previously portable slice back to c99_strict" */
#ifndef MC99W_H
#define MC99W_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

t_u32 mc99w_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* MC99W_H */
