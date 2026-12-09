/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_var.h"

int main(void)
{
    t_assert(hr_var_param((t_u32)3U, (t_u32)4U) == (t_u32)3U);
    t_assert(hr_var_local((t_u32)5U) == (t_u32)5U);
    return 0;
}
