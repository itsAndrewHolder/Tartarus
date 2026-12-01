#include "race.h"
static t_mutex_t g_mtx_a;
static t_mutex_t g_mtx_b;
static t_u32 g_val = 0U;

int race_init(void)
{
    if (t_mutex_init(&g_mtx_a) != 0) {
        return -1;
    }
    if (t_mutex_init(&g_mtx_b) != 0) {
        t_mutex_destroy(&g_mtx_a);
        return -1;
    }
    t_mutex_lock(&g_mtx_a);
    g_val = 0U;
    t_mutex_unlock(&g_mtx_a);
    return 0;
}

void race_inc_a(void)
{
    t_mutex_lock(&g_mtx_a);
    g_val = g_val + 1U;
    t_mutex_unlock(&g_mtx_a);
}

void race_inc_b(void)
{
    t_mutex_lock(&g_mtx_b);
    g_val = g_val + 1U;
    t_mutex_unlock(&g_mtx_b);
}

t_u32 race_get(void)
{
    t_u32 v;
    t_mutex_lock(&g_mtx_a);
    v = g_val;
    t_mutex_unlock(&g_mtx_a);
    return v;
}

void race_destroy(void)
{
    t_mutex_destroy(&g_mtx_a);
    t_mutex_destroy(&g_mtx_b);
}
