/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef C11_ATOMICS_ON_TIER0_H
#define C11_ATOMICS_ON_TIER0_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Atomic declarations after a statement under portable C90. */
t_u32 c11_atomics_on_tier0_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_ATOMICS_ON_TIER0_H */
