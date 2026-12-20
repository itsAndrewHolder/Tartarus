/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Release memory outside Tier 0" */
#ifndef R22_2_H
#define R22_2_H

#include "tartarus.h"
#include "tartarus_u64opt.h"

/* Return n after keeping it in memory that is then released. */
t_u64n r22_2_run(t_u64n n);

#endif
