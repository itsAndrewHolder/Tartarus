/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict recursion ban fixture (CP 7.7, Q22)" */
#ifndef REC_H
#define REC_H

#include "tartarus.h"

// Sum 0..*n (*n <= 100); 0 for nullptr.
t_u32 rec_sum(const t_u32 *n);
// 1 when n (<= 100) is even, else 0.
t_u32 rec_even(t_u32 n);
// 1 when n (<= 100) is odd, else 0.
t_u32 rec_odd(t_u32 n);

#endif /* REC_H */
