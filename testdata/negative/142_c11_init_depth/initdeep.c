/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#include <threads.h>
#include "initdeep.h"

static mtx_t g_mtx;

/* The first use is ten calls below the function that should have set it up. */
static void d10(mtx_t *m) {
    t_i32 rc = mtx_lock(m);
    t_assert(rc == thrd_success);
    rc = mtx_unlock(m);
    t_assert(rc == thrd_success);
}
static void d9(mtx_t *m) { d10(m); }
static void d8(mtx_t *m) { d9(m); }
static void d7(mtx_t *m) { d8(m); }
static void d6(mtx_t *m) { d7(m); }
static void d5(mtx_t *m) { d6(m); }
static void d4(mtx_t *m) { d5(m); }
static void d3(mtx_t *m) { d4(m); }
static void d2(mtx_t *m) { d3(m); }
static void d1(mtx_t *m) { d2(m); }

t_u32 initdeep_run(t_u32 v) {
    t_assert(v <= 100U);
    d1(&g_mtx);
    return v + 1U;
}
