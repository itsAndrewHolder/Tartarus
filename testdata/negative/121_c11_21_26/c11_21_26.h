/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 21.26 negative fixture" */
// C11 fixture
#ifndef C11_21_26_H
#define C11_21_26_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Timed lock on a mutex without timed support (violates Rule 21.26). */
t_u32 c11_21_26_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_21_26_H */
