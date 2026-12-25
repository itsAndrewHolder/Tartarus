/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "np.h"
t_u32 t_np_add(t_u32 a, t_u32 b)
{
    t_assert(a <= (0xFFFFFFFFU - b));
    return a + b;
}
