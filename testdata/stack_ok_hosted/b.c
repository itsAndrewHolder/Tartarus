/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 positive fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#include "stack_ok_host.h"

static t_u64n host_ok_s8(t_u64n seed)
{
    t_u8 buf[1800];

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 8UL) & 0xFFUL);
    return (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_ok_s7(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 7UL) & 0xFFUL);
    sub = host_ok_s8(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_ok_s6(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 6UL) & 0xFFUL);
    sub = host_ok_s7(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

t_u64n stack_ok_host_part2(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 5UL) & 0xFFUL);
    sub = host_ok_s6(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}
