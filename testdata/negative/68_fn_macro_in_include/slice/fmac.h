/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#ifndef FMAC_H
#define FMAC_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Return the sum of a and b. The caller bounds the operands. */
t_u32 fmac_add(t_u32 a, t_u32 b);

#ifdef __cplusplus
}
#endif

#endif /* FMAC_H */
