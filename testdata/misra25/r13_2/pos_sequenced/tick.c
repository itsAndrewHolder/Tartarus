/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "tick.h"

static t_mutex_t tick_lock;
static t_u32 tick_count = 0U;

static t_u32 tick_next(void)
{
    t_u32 tick = 0U;

    t_mutex_lock(&tick_lock);
    t_assert(tick_count < 100U);
    tick_count = tick_count + 1U;
    tick = tick_count;
    t_mutex_unlock(&tick_lock);
    t_assert(tick > 0U);
    return tick;
}

static t_u32 tick_join(t_u32 high, t_u32 low)
{
    t_assert(high <= 100U);
    t_assert(low <= 100U);
    return (high * 1000U) + low;
}

t_i32 tick_start(void)
{
    const t_i32 status = t_mutex_init(&tick_lock);

    t_assert(status == 0);
    t_mutex_lock(&tick_lock);
    tick_count = 0U;
    t_assert(tick_count == 0U);
    t_mutex_unlock(&tick_lock);
    return status;
}

t_u32 tick_pair(void)
{
    const t_u32 first = tick_next();
    const t_u32 second = tick_next();

    t_assert(first > 0U);
    t_assert(second == (first + 1U));
    return tick_join(first, second);
}
