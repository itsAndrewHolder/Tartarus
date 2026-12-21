/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 positive fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#ifndef STACK_OK_HOST_H
#define STACK_OK_HOST_H

#include "tartarus.h"
#include "tartarus_u64opt.h"

/* Second half (4 x 1800 B frames) in b.c. */
t_u64n stack_ok_host_part2(t_u64n seed);

/* Entry chain (8 x 1800 B frames across a.c and b.c: <= 16384 B). */
t_u64n stack_ok_host_entry(t_u64n seed);

#endif /* STACK_OK_HOST_H */
