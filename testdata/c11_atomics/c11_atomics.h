/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Whole-record atomic load and atomic pointer to void" */
// C11 fixture
#ifndef C11_ATOMICS_H
#define C11_ATOMICS_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Whole-record atomic load and atomic pointer to void. */
t_u32 c11_atomics_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_ATOMICS_H */
