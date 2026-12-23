/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ASMDEP_H
#define ASMDEP_H

#include "t_atomic.h"

/* The word's address as a number; it does not fit on 64-bit Windows. */
unsigned long asmdep_address(const t_atomic_u32 *word);

#endif /* ASMDEP_H */
