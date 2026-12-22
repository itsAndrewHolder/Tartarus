/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#include <threads.h>
#include "c11_threads.h"

static mtx_t g_lock;
static cnd_t g_ready;
static t_u32 g_value = 0U;
static t_u32 g_arrivals = 0U;

void c11_threads_init(t_u32 input) {
    t_i32 rc;

    t_assert(input <= 1000U);
    rc = mtx_init(&g_lock, mtx_timed);
    t_assert(rc == thrd_success);
    rc = cnd_init(&g_ready);
    t_assert(rc == thrd_success);

    rc = mtx_lock(&g_lock);
    t_assert(rc == thrd_success);
    g_value = input;
    g_arrivals = 0U;
    rc = mtx_unlock(&g_lock);
    t_assert(rc == thrd_success);
}

// Whichever participant arrives first must execute the wait before the
// second can acquire g_lock. Only the worker contributes to the sum.
static t_u32 rendezvous(t_u32 addend) {
    t_u32 step;
    t_u32 result;
    t_i32 rc;

    rc = mtx_lock(&g_lock);
    t_assert(rc == thrd_success);
    t_assert(g_arrivals < 2U);
    g_value = g_value + addend;
    g_arrivals = g_arrivals + 1U;
    rc = cnd_signal(&g_ready);
    t_assert(rc == thrd_success);
    for (step = 0U; (step < 64U) && (g_arrivals < 2U); ++step) {
        rc = cnd_wait(&g_ready, &g_lock);
        t_assert(rc == thrd_success);
    }
    t_assert(g_arrivals == 2U);
    result = g_value;
    rc = mtx_unlock(&g_lock);
    t_assert(rc == thrd_success);
    return result;
}

t_i32 c11_threads_worker(void *arg) {
    static tss_t s_slot;
    const void *got;
    t_i32 rc;

    t_assert(arg != NULL);
    rc = tss_create(&s_slot, NULL);
    t_assert(rc == thrd_success);
    rc = tss_set(s_slot, arg);
    t_assert(rc == thrd_success);
    got = tss_get(s_slot);
    t_assert(got == arg);
    tss_delete(s_slot);
    (void)rendezvous(1U);
    return 0;
}

t_u32 c11_threads_wait(void) {
    return rendezvous(0U);
}

void c11_threads_destroy(void) {
    cnd_destroy(&g_ready);
    mtx_destroy(&g_lock);
}
