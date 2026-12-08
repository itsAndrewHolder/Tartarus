/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "objmac.h"

t_u32 objmac_mark(t_u32 a)
{
    return a ^ K_SENT;
}
