#include "intwidth.h"

t_u32 intwidth_check(t_u32 bytes)
{
    t_assert(bytes == 2U);
    return bytes * 8U;
}
