/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef RESERVED_H
#define RESERVED_H

#include "tartarus.h"

/* Return one when the lane has a clock to read, else zero. */
t_u32 reserved_has_clock(void);

#endif
