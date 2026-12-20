/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_14.h"
#include "t_host.h"
#include <string.h>

t_u32 d4_14_run(void)
{
    const t_u8 values[4] = { 1U, 1U, 1U, 1U };
    t_u32 n = t_host_count();
    t_u8 dst[4];
    (void)memcpy(dst, values, n);
    return dst[0];
}
