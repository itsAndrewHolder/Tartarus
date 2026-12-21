/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_ok_fs.h"

t_u32 stack_ok_fs_entry(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 1U) & 0xFFU);
    sub = stack_ok_fs_leaf(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}
