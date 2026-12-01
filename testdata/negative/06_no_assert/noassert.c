#include "noassert.h"
t_u32 noassert_calc(t_u32 x)
{
    t_u32 a = x + 1U;
    t_u32 b = a + 2U;
    t_u32 c = b + 3U;
    t_u32 d = c + 4U;
    t_u32 e = d + 5U;
    t_u32 f = e + 6U;
    t_u32 g = f + 7U;
    t_u32 h = g + 8U;
    t_u32 j = h + 9U;
    t_u32 k = j + 10U;
    return k;
}
