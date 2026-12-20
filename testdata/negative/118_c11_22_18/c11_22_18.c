/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.18 negative fixture" */
#include <threads.h>
#include "c11_22_18.h"

static mtx_t g_mtx;

static t_i32 acquire(mtx_t *mutex) {
    return mtx_lock(mutex);
}

t_u32 c11_22_18_run(t_u32 v) {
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
    rc = acquire(&g_mtx);
    t_assert(rc == thrd_success);
    return v + 1U;
}
