/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "fmac.h"
#include "../include/owned_macro.h"

t_u32 fmac_add(t_u32 a, t_u32 b)
{
    return ADD_IT(a, b);
}
