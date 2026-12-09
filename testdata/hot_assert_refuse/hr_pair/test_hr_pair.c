/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_pair.h"

int main(void)
{
    t_assert(hr_pair_keep((t_u32)6U, (t_u32)3U) == (t_u32)6U);
    return 0;
}
