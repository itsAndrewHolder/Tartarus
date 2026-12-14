/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_14.h"
#include "t_host.h"

t_u32 d4_14_run(void)
{
    const t_u8 values[4] = { 1U, 1U, 1U, 1U };
    t_u32 n = t_host_count();
    t_u32 result = 0U;
    if (n < 4U) {
        result = values[n];
    }
    return result;
}
