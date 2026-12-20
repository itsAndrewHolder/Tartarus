/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.16 negative fixture" */
#include <threads.h>
#include "c11_22_16.h"

static mtx_t g_mtx;
static thrd_t g_thread;

static t_i32 worker(void *arg) {
    t_assert(arg != NULL);
    return mtx_unlock(&g_mtx);
}

t_u32 c11_22_16_run(t_u32 v) {
    t_i32 rc;
    t_assert(v <= 100U);
    // Static negative path. Runtime tests use 1 to avoid undefined behaviour or a blocked wait.
    if (v != 0U) {
        return v + 1U;
    }
    rc = mtx_init(&g_mtx, mtx_plain);
    t_assert(rc == thrd_success);
    rc = mtx_lock(&g_mtx);
    t_assert(rc == thrd_success);
    rc = thrd_create(&g_thread, &worker, &v);
    t_assert(rc == thrd_success);
    rc = thrd_join(g_thread, NULL);
    t_assert(rc == thrd_success);
    return v + 1U;
}
