/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <threads.h>
#include "c11_on_tier0.h"

static thrd_t g_thr;

static t_i32 worker_fn(void *arg) {
    t_assert(arg == NULL);
    return 0;
}

t_u32 c11_on_tier0_run(t_u32 v) {
    t_assert(v <= 100U);
    t_i32 rc = thrd_create(&g_thr, &worker_fn, NULL);
    t_assert(rc == thrd_success);
    rc = thrd_detach(g_thr);
    t_assert(rc == thrd_success);
    rc = thrd_join(g_thr, NULL);
    t_assert(rc == thrd_success);
    return v + 1U;
}
