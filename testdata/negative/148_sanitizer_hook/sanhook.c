/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="negative fixture: MSan" */
#include "sanhook.h"

t_i32 sanhook_check(t_u32 idx)
{
    t_u32 buf[2];
    __typeof__(buf[0]) got;

    t_assert(idx < 2U);
    buf[0] = 10U;
    got = buf[idx]; /* PLANTED: buf[1] was never set */
    return (got == 12345U) ? 0 : 1;
}
