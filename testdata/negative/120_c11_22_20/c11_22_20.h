/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.20 negative fixture" */
// C11 fixture
#ifndef C11_22_20_H
#define C11_22_20_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Thread-specific key accessed before creation or overwritten while live (violates Rule 22.20). */
t_u32 c11_22_20_run(t_u32 v);

#ifdef __cplusplus
}
#endif

#endif /* C11_22_20_H */
