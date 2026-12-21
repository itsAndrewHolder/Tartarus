/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef ATOMIC_HOSTED_H
#define ATOMIC_HOSTED_H

#include "tartarus.h"
#include "t_atomic.h"

/* Run a single-thread atomic round-trip and return the final word value. */
t_u32 atomic_hosted_roundtrip(t_u32 seed, t_u32 delta);

#endif /* ATOMIC_HOSTED_H */
