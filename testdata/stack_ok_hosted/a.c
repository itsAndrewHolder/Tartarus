/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 positive fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#include "stack_ok_host.h"

static t_u64n host_ok_s4(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 4UL) & 0xFFUL);
    sub = stack_ok_host_part2(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_ok_s3(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 3UL) & 0xFFUL);
    sub = host_ok_s4(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_ok_s2(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 2UL) & 0xFFUL);
    sub = host_ok_s3(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

t_u64n stack_ok_host_entry(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 1UL) & 0xFFUL);
    sub = host_ok_s2(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}
