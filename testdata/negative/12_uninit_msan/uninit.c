#include "uninit.h"

int uninit_check(t_u32 idx)
{
    int buf[2];
    T_ASSERT(idx < 2U);
    buf[0] = 10;
    return (buf[idx] > 10) ? 1 : 0;
}
