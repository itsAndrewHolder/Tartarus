/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.12 negative fixture" */
#include <threads.h>
#include "c11_22_12.h"

static mtx_t g_mtx;

t_u32 c11_22_12_run(t_u32 v) {
    t_u32 sz;
    t_assert(v <= 100U);
    if (mtx_init(&g_mtx, mtx_plain) != thrd_success) {
        return 0U;
    }
    sz = (t_u32)sizeof(g_mtx);
    mtx_destroy(&g_mtx);
    return v + sz;
}
