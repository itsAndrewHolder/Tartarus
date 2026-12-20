/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "concurrency_ok.h"

static t_mutex_t g_left;
static t_mutex_t g_right;

static void inner(t_mutex_t *m, t_i32 *value)
{
    t_mutex_lock(m);
    *value = 1;
    t_mutex_unlock(m);
}

static void outer(t_i32 *value)
{
    t_mutex_lock(&g_left);
    inner(&g_right, value);
    t_mutex_unlock(&g_left);
}

static t_i32 read_inner(t_mutex_t *m, const t_i32 *value)
{
    t_i32 result;

    t_mutex_lock(m);
    result = *value;
    t_mutex_unlock(m);
    return result;
}

static t_i32 read_outer(t_mutex_t *m, const t_i32 *value)
{
    t_i32 result;

    t_mutex_lock(m);
    result = read_inner(&g_right, value);
    t_mutex_unlock(m);
    return result;
}

t_i32 concurrency_ok_run(void)
{
    t_i32 value = 0;
    t_i32 result;

    if (t_mutex_init(&g_left) != 0) {
        return -1;
    }
    if (t_mutex_init(&g_right) != 0) {
        t_mutex_destroy(&g_left);
        return -2;
    }

    outer(&value);
    result = read_outer(&g_left, &value);
    t_assert(result == 1);

    t_mutex_destroy(&g_right);
    t_mutex_destroy(&g_left);
    return result;
}
