#include "sym.h"

t_u32 sym_clamp(t_u32 x)
{
    t_u32 res = x;
    if (x > 255U) {
        res = 255U;
    }
    T_ASSERT(res < 255U);
    return res;
}
