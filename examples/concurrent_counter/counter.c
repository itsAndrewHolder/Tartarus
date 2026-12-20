/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "counter.h"

static t_mutex_t g_counter_lock;
static t_u32 g_counter_value = 0U;
static t_u32 g_counter_limit = 0U;
static t_bool g_counter_initialized = T_FALSE;

t_counter_status_t counter_init(t_u32 limit)
{
    if (limit == 0U) {
        return COUNTER_ERR_ARG;
    }
    if (t_mutex_init(&g_counter_lock) != 0) {
        return COUNTER_ERR_INIT;
    }

    t_mutex_lock(&g_counter_lock);
    g_counter_value = 0U;
    g_counter_limit = limit;
    g_counter_initialized = T_TRUE;
    t_assert(g_counter_limit > 0U);
    t_mutex_unlock(&g_counter_lock);

    return COUNTER_OK;
}

t_counter_status_t counter_add(t_u32 delta, t_u32 *out_value)
{
    t_u32 cur;
    t_u32 lim;

    if (out_value == NULL) {
        return COUNTER_ERR_ARG;
    }

    t_mutex_lock(&g_counter_lock);
    t_assert(g_counter_initialized == T_TRUE);
    cur = g_counter_value;
    lim = g_counter_limit;
    if (delta > (lim - cur)) {
        t_mutex_unlock(&g_counter_lock);
        return COUNTER_ERR_OVF;
    }
    g_counter_value = cur + delta;
    *out_value = g_counter_value;
    t_mutex_unlock(&g_counter_lock);

    return COUNTER_OK;
}

t_counter_status_t counter_get(t_u32 *out_value)
{
    if (out_value == NULL) {
        return COUNTER_ERR_ARG;
    }

    t_mutex_lock(&g_counter_lock);
    t_assert(g_counter_initialized == T_TRUE);
    *out_value = g_counter_value;
    t_mutex_unlock(&g_counter_lock);

    return COUNTER_OK;
}

void counter_destroy(void)
{
    t_mutex_lock(&g_counter_lock);
    g_counter_value = 0U;
    g_counter_limit = 0U;
    g_counter_initialized = T_FALSE;
    t_mutex_unlock(&g_counter_lock);

    t_mutex_destroy(&g_counter_lock);
}
