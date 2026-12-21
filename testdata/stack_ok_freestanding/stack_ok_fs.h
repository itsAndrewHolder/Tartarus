/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef STACK_OK_FS_H
#define STACK_OK_FS_H

#include "tartarus.h"

/* Leaf step using an 1800-byte local frame in b.c. */
t_u32 stack_ok_fs_leaf(t_u32 seed);

/* Entry step in a.c calling stack_ok_fs_leaf in b.c (3664 B cumulative <= 4096 B). */
t_u32 stack_ok_fs_entry(t_u32 seed);

#endif /* STACK_OK_FS_H */
