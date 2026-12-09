#include "divz.h"

t_u16 divz_ratio(t_u16 num, t_u16 den)
{
    t_assert(num > 0U);
    return (t_u16)(num / den);
}
