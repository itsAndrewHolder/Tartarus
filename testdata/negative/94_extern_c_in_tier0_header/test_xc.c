/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "xc.h"

int main(void)
{
    t_assert(xc_inc((t_u32)1U) == (t_u32)2U);
    t_assert(xc_inc((t_u32)0xFFFFFFFFUL) == (t_u32)0U);
    return 0;
}
