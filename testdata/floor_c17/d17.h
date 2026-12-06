/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason="C17 _Static_assert and line comments" */
#ifndef D17_H
#define D17_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C17 header
/* Add two bounded unsigned 32-bit integers with C17 _Static_assert. */
t_u32 d17_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* D17_H */
