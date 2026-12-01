#include "oob.h"
t_u8 oob_at(t_u32 idx)
{
    t_u8 arr[4];
    arr[0] = 1U;
    arr[1] = 2U;
    arr[2] = 3U;
    arr[3] = 4U;
    return arr[idx];
}
