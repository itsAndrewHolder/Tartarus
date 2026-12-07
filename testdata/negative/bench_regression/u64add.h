/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Native LP64 64-bit unsigned operator fixture (CP 4.1)" */
#ifndef U64ADD_H
#define U64ADD_H

#include "tartarus.h"
#include "tartarus_u64opt.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Add two native 64-bit unsigned values with saturation. */
t_u64n u64add_sat(t_u64n a, t_u64n b);

#ifdef __cplusplus
}
#endif

#endif /* U64ADD_H */
