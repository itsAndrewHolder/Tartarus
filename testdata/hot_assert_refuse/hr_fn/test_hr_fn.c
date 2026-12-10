/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_fn.h"

int main(void)
{
    t_assert(hr_fn_low((t_u32)0x12345U) == (t_u32)0x2345U);
    return 0;
}
