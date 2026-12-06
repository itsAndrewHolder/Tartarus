/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 _Static_assert and line comments" */
#ifndef D11_H
#define D11_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C11 header
/* Add two bounded unsigned 32-bit integers with C11 _Static_assert. */
t_u32 d11_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* D11_H */
