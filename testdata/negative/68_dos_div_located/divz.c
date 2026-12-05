#include "divz.h"

t_u16 divz_ratio(t_u16 num, t_u16 den)
{
    T_ASSERT(num > 0U);
    return (t_u16)(num / den);
}
