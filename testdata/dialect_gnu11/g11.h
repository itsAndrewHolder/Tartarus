/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux fixture using __attribute__ and typeof" */
#ifndef G11_H
#define G11_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Add two bounded unsigned 32-bit integers using GNU11 extensions. */
__attribute__((warn_unused_result)) t_u32 g11_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* G11_H */
