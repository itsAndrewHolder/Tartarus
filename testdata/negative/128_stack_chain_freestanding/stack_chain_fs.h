/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef STACK_CHAIN_FS_H
#define STACK_CHAIN_FS_H

#include "tartarus.h"

/* Run a six-deep call chain whose cumulative stack exceeds the 4096 B freestanding ceiling. */
t_u32 stack_chain_fs_entry(t_u32 seed);

#endif /* STACK_CHAIN_FS_H */
