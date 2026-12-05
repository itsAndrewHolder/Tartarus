/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "undefx.h"

t_i32 undefx_compute(t_i32 seed)
{
    t_i32 base = 0;

    T_ASSERT((seed >= 0L) && (seed < 1000L));
    base = t_missing_symbol(seed); /* undefined at link time: E2028 */
    return base + 1L;
}
