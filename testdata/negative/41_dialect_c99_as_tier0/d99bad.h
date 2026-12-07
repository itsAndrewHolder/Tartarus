/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef D99BAD_H
#define D99BAD_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Add two bounded unsigned 32-bit integers. */
t_u32 d99bad_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* D99BAD_H */
