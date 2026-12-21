/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef ATOMIC_UNORDERED_H
#define ATOMIC_UNORDERED_H

#include "tartarus.h"
#include "t_atomic.h"

/* Load a word set to v twice, through hidden-order paths, and return the sum. */
t_u32 atomic_unordered_run(t_u32 v);

#endif /* ATOMIC_UNORDERED_H */
