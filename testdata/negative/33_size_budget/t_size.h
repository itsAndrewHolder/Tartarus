/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_SIZE_H
#define T_SIZE_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Returns the smaller of a and b. */
t_u16 t_size_min(t_u16 a, t_u16 b);

#ifdef __cplusplus
}
#endif

#endif /* T_SIZE_H */
