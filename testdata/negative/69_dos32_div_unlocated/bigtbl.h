/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef BIGTBL_H
#define BIGTBL_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Return constant-table entry at idx with offset tag. */
t_u8 bigtbl_get(t_u32 idx);

/* Return weighted sum of first count table entries (count <= 8). */
t_u32 bigtbl_sum(t_u32 count);

/* Divide a table-derived value by den (den must be non-zero). */
t_u32 bigtbl_ratio(t_u32 den);

#ifdef __cplusplus
}
#endif

#endif /* BIGTBL_H */
