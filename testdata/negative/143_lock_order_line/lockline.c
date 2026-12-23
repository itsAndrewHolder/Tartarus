/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#include <threads.h>
#include "lockline.h"

static mtx_t g_a;
static mtx_t g_b;

#line 10 "/gen/locks.y"
static void ab(void) {
    (void)mtx_lock(&g_a);
    (void)mtx_lock(&g_b);
    (void)mtx_unlock(&g_b);
    (void)mtx_unlock(&g_a);
}

static void ba(void) {
    (void)mtx_lock(&g_b);
    (void)mtx_lock(&g_a);
    (void)mtx_unlock(&g_a);
    (void)mtx_unlock(&g_b);
}

t_i32 lockline_run(void) {
    if (mtx_init(&g_a, mtx_plain) != thrd_success) {
        return 0;
    }
    if (mtx_init(&g_b, mtx_plain) != thrd_success) {
        mtx_destroy(&g_a);
        return 0;
    }
    ab();
    ba();
    mtx_destroy(&g_b);
    mtx_destroy(&g_a);
    return 1;
}
