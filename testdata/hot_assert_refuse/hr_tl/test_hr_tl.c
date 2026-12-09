/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_tl.h"

int main(void)
{
    t_assert(hr_tl_typedef((t_u32)9U) == (t_u32)9U);
    t_assert(hr_tl_label((t_u32)13U) == (t_u32)5U);
    return 0;
}
