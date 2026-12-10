/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_tl.h"

t_u32 hr_tl_typedef(t_u32 x)
{
    typedef t_u32 hr_tl_word;
    t_hot_assert(((hr_tl_word)x & (hr_tl_word)1U) <= (hr_tl_word)1U);
    return x;
}

t_u32 hr_tl_label(t_u32 x)
{
    t_u32 r = x & (t_u32)7U;
    if (r == (t_u32)0U) {
        goto check;
    }
    r = r - (t_u32)1U;
    r = r + (t_u32)1U;
check:
    t_hot_assert(r < (t_u32)8U);
    return r;
}
