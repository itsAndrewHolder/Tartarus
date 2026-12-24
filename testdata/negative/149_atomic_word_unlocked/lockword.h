/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef LOCKWORD_H
#define LOCKWORD_H

#include "tartarus_sync.h"
#include "t_atomic.h"

/* Store next in both words; return the value before in the first. */
t_u32 lockword_ordered(t_u32 next);
/* Read the words in ways that no order protects. */
t_u32 lockword_plain(void);

#endif /* LOCKWORD_H */
