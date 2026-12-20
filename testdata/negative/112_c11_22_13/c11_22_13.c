/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.13 negative fixture" */
#include <threads.h>
#include "c11_22_13.h"

t_u32 c11_22_13_run(t_u32 v) {
    mtx_t local_mtx;
    t_i32 rc;
    t_assert(v <= 100U);
    rc = mtx_init(&local_mtx, mtx_plain);
    t_assert(rc == thrd_success);
    rc = mtx_lock(&local_mtx);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(&local_mtx);
    t_assert(rc == thrd_success);
    mtx_destroy(&local_mtx);
    return v + 1U;
}
