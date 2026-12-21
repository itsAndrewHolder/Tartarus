/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 21.25 negative fixture" */
// C11 fixture
#ifndef C11_21_25_H
#define C11_21_25_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Atomic operations with weaker orders than seq_cst (violates Rule 21.25). */
t_u32 c11_21_25_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_21_25_H */
