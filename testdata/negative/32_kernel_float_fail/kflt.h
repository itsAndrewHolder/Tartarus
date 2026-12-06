/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Negative fixture: float multiply in gnu11_kernel" */
#ifndef KFLT_H
#define KFLT_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Deliberately use float multiply in kernel profile. */
t_u32 kflt_scale(t_u32 x);

#ifdef __cplusplus
}
#endif

#endif /* KFLT_H */
