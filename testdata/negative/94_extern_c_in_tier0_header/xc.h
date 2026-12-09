/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef XC_H
#define XC_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Return x plus one, wrapping at 2^32. */
t_u32 xc_inc(t_u32 x);

#ifdef __cplusplus
}
#endif

#endif /* XC_H */
