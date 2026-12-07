/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments and mixed declarations" */
#ifndef D99_H
#define D99_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C99 header
/* Add two bounded unsigned 32-bit integers using C99 mixed declarations. */
t_u32 d99_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* D99_H */
