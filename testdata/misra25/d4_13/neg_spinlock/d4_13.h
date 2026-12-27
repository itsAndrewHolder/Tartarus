/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_spinlock.h"

/* Add n to *sum under lock, unless the sum would pass limit. */
t_bool d4_13_add(t_spinlock_t *lock, t_u32 *sum, t_u32 n, t_u32 limit);

#endif
