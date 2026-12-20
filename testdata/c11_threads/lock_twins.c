/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Static C11 thread rule twins" */
#include <threads.h>
#include "tartarus.h"

// Native lint probe for the C11/C17 thread visitor, separate from the executable slice.
static void lock_twins(void) {
    static mtx_t mutex;
    static tss_t key;
    struct timespec deadline = { 1, 0 };
    t_i32 rc;

    rc = tss_create(&key, NULL);
    t_assert(rc == thrd_success);
    rc = tss_set(key, &deadline);
    t_assert(rc == thrd_success);
    tss_delete(key);

    rc = mtx_init(&mutex, mtx_recursive | mtx_timed);
    t_assert(rc == thrd_success);
    rc = mtx_lock(&mutex);
    t_assert(rc == thrd_success);
    if (mtx_timedlock(&mutex, &deadline) == thrd_success) {
        rc = mtx_unlock(&mutex);
        t_assert(rc == thrd_success);
    }
    rc = mtx_unlock(&mutex);
    t_assert(rc == thrd_success);
    mtx_destroy(&mutex);
}

int main(void) {
    lock_twins();
    return 0;
}
