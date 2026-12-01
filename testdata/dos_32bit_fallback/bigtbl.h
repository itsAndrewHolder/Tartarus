/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef BIGTBL_H
#define BIGTBL_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

t_u8 bigtbl_get(t_u32 idx);
t_u32 bigtbl_sum(t_u32 count);

#ifdef __cplusplus
}
#endif

#endif /* BIGTBL_H */
