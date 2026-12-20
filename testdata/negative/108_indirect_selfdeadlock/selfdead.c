/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include "selfdead.h"

static t_mutex_t g_mtx;

/* B locks g_mtx; when A calls B while already holding g_mtx this is an
 * indirect self-deadlock (chain A -> B), invisible to per-function tracking. */
static void B(t_mutex_t *m)
{
    t_mutex_lock(m);
    t_mutex_unlock(m);
}

static void A(void)
{
    t_mutex_lock(&g_mtx);
    B(&g_mtx);
    t_mutex_unlock(&g_mtx);
}

t_i32 selfdead_run(void)
{
    if (t_mutex_init(&g_mtx) != 0) {
        return 0;
    }
    A();
    t_mutex_destroy(&g_mtx);
    return 1;
}
