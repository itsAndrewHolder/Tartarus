/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 21.26 negative fixture" */
#include <threads.h>
#include "c11_21_26.h"

static mtx_t g_mtx;

t_u32 c11_21_26_run(t_u32 v) {
    struct timespec deadline = { 1, 0 };
    t_i32 rc;
    t_assert(v <= 100U);
    // Static negative path. Runtime tests use 1 to avoid undefined behaviour or a blocked wait.
    if (v != 0U) {
        return v + 1U;
    }
    rc = mtx_init(&g_mtx, mtx_plain);
    t_assert(rc == thrd_success);
    rc = mtx_timedlock(&g_mtx, &deadline);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&g_mtx);
    t_assert(rc == thrd_success);
    return v + 1U;
}
