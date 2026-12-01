#include "ediv.h"

t_u32 ediv_first_byte(void)
{
    t_u32 v = 0x01020304UL;
    const t_u8 *p = (const t_u8 *)&v;
    return (t_u32)p[0];
}
