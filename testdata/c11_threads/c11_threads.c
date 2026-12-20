/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#include <threads.h>
#include "c11_threads.h"

// C11 threads positive fixture source. CP 9.4 pairs every wait with g_lock.
static mtx_t g_lock;
static cnd_t g_ready;
static tss_t g_slot;
static t_u32 g_value = 0U;
static t_u32 g_done = 0U;

static t_i32 worker_fn(void *arg) {
    const void *got;
    t_i32 rc;

    t_assert(arg != NULL);
    rc = tss_set(g_slot, arg);
    t_assert(rc == thrd_success);
    got = tss_get(g_slot);
    t_assert(got == arg);

    rc = mtx_lock(&g_lock);
    t_assert(rc == thrd_success);
    g_value = g_value + 1U;
    g_done = 1U;
    rc = cnd_signal(&g_ready);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&g_lock);
    t_assert(rc == thrd_success);
    return 0;
}

t_bool c11_threads_run(t_u32 input, t_u32 *out_value) {
    static thrd_t s_worker;
    t_u32 step;
    t_u32 result = 0U;
    t_u32 tag = 1U;
    t_i32 rc;

    if ((out_value == NULL) || (input > 1000U)) {
        return T_FALSE;
    }
    rc = mtx_init(&g_lock, mtx_timed);
    t_assert(rc == thrd_success);
    rc = cnd_init(&g_ready);
    t_assert(rc == thrd_success);
    rc = tss_create(&g_slot, NULL);
    t_assert(rc == thrd_success);

    rc = mtx_lock(&g_lock);
    t_assert(rc == thrd_success);
    g_value = input;
    g_done = 0U;
    rc = mtx_unlock(&g_lock);
    t_assert(rc == thrd_success);

    rc = thrd_create(&s_worker, &worker_fn, &tag);
    t_assert(rc == thrd_success);

    rc = mtx_lock(&g_lock);
    t_assert(rc == thrd_success);
    for (step = 0U; (step < 64U) && (g_done == 0U); ++step) {
        rc = cnd_wait(&g_ready, &g_lock);
        t_assert(rc == thrd_success);
    }
    result = g_value;
    rc = mtx_unlock(&g_lock);
    t_assert(rc == thrd_success);

    rc = thrd_join(s_worker, NULL);
    t_assert(rc == thrd_success);

    cnd_destroy(&g_ready);
    mtx_destroy(&g_lock);
    tss_delete(g_slot);

    *out_value = result;
    return T_TRUE;
}
