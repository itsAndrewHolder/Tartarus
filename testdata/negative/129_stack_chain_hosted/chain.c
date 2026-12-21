/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 negative fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#include "stack_chain_host.h"

static t_u64n host_step10(t_u64n seed)
{
    t_u8 buf[1800];

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 10UL) & 0xFFUL);
    return (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step9(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 9UL) & 0xFFUL);
    sub = host_step10(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step8(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 8UL) & 0xFFUL);
    sub = host_step9(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step7(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 7UL) & 0xFFUL);
    sub = host_step8(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step6(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 6UL) & 0xFFUL);
    sub = host_step7(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step5(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 5UL) & 0xFFUL);
    sub = host_step6(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step4(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 4UL) & 0xFFUL);
    sub = host_step5(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step3(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 3UL) & 0xFFUL);
    sub = host_step4(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

static t_u64n host_step2(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 2UL) & 0xFFUL);
    sub = host_step3(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}

t_u64n stack_chain_host_entry(t_u64n seed)
{
    t_u8 buf[1800];
    t_u64n sub;

    t_assert(seed < 1000000UL);
    buf[0U] = (t_u8)(seed & 0xFFUL);
    buf[1799U] = (t_u8)((seed + 1UL) & 0xFFUL);
    sub = host_step2(seed + 1UL);
    return sub + (t_u64n)buf[0U] + (t_u64n)buf[1799U];
}
