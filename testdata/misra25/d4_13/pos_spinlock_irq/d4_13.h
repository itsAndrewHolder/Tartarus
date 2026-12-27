/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_spinlock.h"

/* Take one from *left with interrupts off; false when none is left. */
t_bool d4_13_take(t_u32 *left);

#endif
