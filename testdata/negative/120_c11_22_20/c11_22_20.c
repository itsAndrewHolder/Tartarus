/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.20 negative fixture" */
#include <threads.h>
#include "c11_22_20.h"

static tss_t g_key;

t_u32 c11_22_20_run(t_u32 v) {
    t_i32 rc;
    t_assert(v <= 100U);
    // Static negative path. Runtime tests use 1 to avoid undefined behaviour or a blocked wait.
    if (v != 0U) {
        return v + 1U;
    }
    rc = tss_set(g_key, &v);
    t_assert(rc == thrd_success);
    rc = tss_create(&g_key, NULL);
    t_assert(rc == thrd_success);
    return v + 1U;
}
