#include "adcl.h"
t_u32 adcl_hidden_add(t_u32 a, t_u32 b);
t_u32 adcl_twice(t_u32 a)
{
    return adcl_hidden_add(a, a);
}
