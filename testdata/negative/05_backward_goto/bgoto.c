#include "bgoto.h"
t_u32 bgoto_count(t_u32 n)
{
    t_u32 i = 0U;
    T_ASSERT(n < 100U);
again:
    if (i < n) {
        i = i + 1U;
        goto again;
    }
    return i;
}
