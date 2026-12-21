/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 negative fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#ifndef STACK_CHAIN_HOST_H
#define STACK_CHAIN_HOST_H

#include "tartarus.h"
#include "tartarus_u64opt.h"

/* Run a ten-deep call chain whose cumulative stack exceeds the 16384 B hosted ceiling. */
t_u64n stack_chain_host_entry(t_u64n seed);

#endif /* STACK_CHAIN_HOST_H */
