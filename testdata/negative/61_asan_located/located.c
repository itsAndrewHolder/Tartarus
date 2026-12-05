#include "located.h"
t_u8 located_write(t_u32 idx, t_u8 v)
{
    t_u8 buf[4];
    t_u8 *p;
    buf[0] = 0U;
    p = buf;
    p[idx] = v;
    return buf[0];
}
