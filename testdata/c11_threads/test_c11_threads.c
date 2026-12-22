/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#include <threads.h>
#include "c11_threads.h"

// The fixture driver owns the native thread and the lifetime of its argument.
static t_bool c11_threads_run(t_u32 input, t_u32 *out_value) {
    static thrd_t worker;
    t_u32 tag = 1U;
    t_i32 worker_result = -1;
    t_i32 rc;

    if ((out_value == NULL) || (input > 1000U)) {
        return T_FALSE;
    }
    c11_threads_init(input);
    rc = thrd_create(&worker, &c11_threads_worker, &tag);
    t_assert(rc == thrd_success);
    *out_value = c11_threads_wait();
    rc = thrd_join(worker, &worker_result);
    t_assert(rc == thrd_success);
    t_assert(worker_result == 0);
    c11_threads_destroy();
    return T_TRUE;
}

int main(void) {
    t_u32 out = 0U;
    t_bool ok;

    ok = c11_threads_run(41U, NULL);
    t_assert(ok == T_FALSE);
    ok = c11_threads_run(1001U, &out);
    t_assert(ok == T_FALSE);
    ok = c11_threads_run(1000U, &out);
    t_assert(ok == T_TRUE);
    t_assert(out == 1001U);
    ok = c11_threads_run(41U, &out);
    t_assert(ok == T_TRUE);
    t_assert(out == 42U);
    t_emit_u32("result", out);
    return 0;
}
