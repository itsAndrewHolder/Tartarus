/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "tp.h"

t_u32 t_tp_add(t_u32 a, t_u32 b)
{
    return t_wrap_add_u32(a, b);
}

t_u8 t_tp_status(t_u32 sum)
{
    t_u8 code = (t_u8)1U;

    if (sum == 5U) {
        code = (t_u8)3U;
    }
    return code;
}
