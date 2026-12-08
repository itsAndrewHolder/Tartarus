/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef OBJMAC_H
#define OBJMAC_H

#include "tartarus.h"

/* The sentinel as a macro: the defect this fixture carries. */
#define K_SENT 0x1234U

/* Return a with the sentinel bits flipped. */
t_u32 objmac_mark(t_u32 a);

#endif /* OBJMAC_H */
