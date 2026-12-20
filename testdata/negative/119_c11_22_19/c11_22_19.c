/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.19 negative fixture" */
#include <threads.h>
#include "c11_22_19.h"

static mtx_t g_mtx;
static mtx_t g_other;
static cnd_t g_ready;

t_u32 c11_22_19_run(t_u32 v) {
    t_i32 rc;
    t_assert(v <= 100U);
    // Static negative path. Runtime tests use 1 to avoid undefined behaviour or a blocked wait.
    if (v != 0U) {
        return v + 1U;
    }
    rc = mtx_init(&g_mtx, mtx_plain);
    t_assert(rc == thrd_success);
    rc = mtx_init(&g_other, mtx_plain);
    t_assert(rc == thrd_success);
    rc = cnd_init(&g_ready);
    t_assert(rc == thrd_success);
    rc = mtx_lock(&g_mtx);
    t_assert(rc == thrd_success);
    rc = cnd_wait(&g_ready, &g_mtx);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&g_mtx);
    t_assert(rc == thrd_success);
    rc = mtx_lock(&g_other);
    t_assert(rc == thrd_success);
    rc = cnd_wait(&g_ready, &g_other);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&g_other);
    t_assert(rc == thrd_success);
    return v + 1U;
}
