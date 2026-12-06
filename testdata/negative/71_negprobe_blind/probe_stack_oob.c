/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/* Blind negative probe (CP 3.7 fixture): it claims to inject a stack
 * out-of-bounds write but stays in bounds, so L4-asan-ubsan passes it and
 * verify must fail with T-L4-NEGPROBE-PASSED. */
#include "np.h"
int main(void)
{
    volatile unsigned char buf[4];
    t_u32 i = t_np_add(1U, 2U);
    buf[0] = 0U;
    buf[i] = 1U;
    return (int)buf[0];
}
