/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.14 negative fixture" */
#include <threads.h>
#include "c11_22_14.h"

static mtx_t g_mtx;

t_u32 c11_22_14_run(t_u32 v) {
    t_i32 rc;
    t_assert(v <= 100U);
    if (v > 10U) {
        rc = mtx_init(&g_mtx, mtx_plain);
        t_assert(rc == thrd_success);
    }
    rc = mtx_lock(&g_mtx);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&g_mtx);
    t_assert(rc == thrd_success);
    mtx_destroy(&g_mtx);
    return v + 1U;
}
