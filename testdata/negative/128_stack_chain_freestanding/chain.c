/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_chain_fs.h"

static t_u32 chain_step6(t_u32 seed)
{
    t_u8 buf[1800];

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 6U) & 0xFFU);
    return (t_u32)buf[0U] + (t_u32)buf[1799U];
}

static t_u32 chain_step5(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 5U) & 0xFFU);
    sub = chain_step6(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}

static t_u32 chain_step4(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 4U) & 0xFFU);
    sub = chain_step5(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}

static t_u32 chain_step3(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 3U) & 0xFFU);
    sub = chain_step4(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}

static t_u32 chain_step2(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 2U) & 0xFFU);
    sub = chain_step3(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}

t_u32 stack_chain_fs_entry(t_u32 seed)
{
    t_u8 buf[1800];
    t_u32 sub;

    t_assert(seed < 1000000U);
    buf[0U] = (t_u8)(seed & 0xFFU);
    buf[1799U] = (t_u8)((seed + 1U) & 0xFFU);
    sub = chain_step2(seed + 1U);
    return sub + (t_u32)buf[0U] + (t_u32)buf[1799U];
}
