/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef ASSERTHOT_H
#define ASSERTHOT_H

#include "tartarus.h"

/* Return a nonzero input after checking its precondition. */
t_u32 asserthot_check(t_u32 n);

#endif
