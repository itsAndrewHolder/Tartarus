/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef UROK_H
#define UROK_H

#include "tartarus.h"
#include "t_u64.h"

/* Add v to *acc (whole-value read and write through a pointer). */
void urok_acc(t_u64 *acc, t_u32 v);

/* Return the larger of a and b (whole values chosen by t_u64_cmp). */
t_u64 urok_max(t_u64 a, t_u64 b);

/* Return the high half of a * b, and its low half in *lo. */
t_u32 urok_mul_hi(t_u32 a, t_u32 b, t_u32 *lo);

#endif /* UROK_H */
