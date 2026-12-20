/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.13 negative fixture" */
// C11 fixture
#ifndef C11_22_13_H
#define C11_22_13_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Declare a mutex with automatic storage duration (violates Rule 22.13). */
t_u32 c11_22_13_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_22_13_H */
