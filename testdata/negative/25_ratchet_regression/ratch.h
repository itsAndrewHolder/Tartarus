/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef RATCH_H
#define RATCH_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

t_u32 ratch_step_a(t_u32 x);
t_u32 ratch_step_b(t_u32 x);

#ifdef __cplusplus
}
#endif

#endif /* RATCH_H */
