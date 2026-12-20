/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#include "c11_threads.h"

// C11 threads positive fixture test
int main(void) {
    t_u32 out = 0U;
    t_bool ok;

    ok = c11_threads_run(41U, NULL);
    t_assert(ok == T_FALSE);

    ok = c11_threads_run(41U, &out);
    t_assert(ok == T_TRUE);
    t_assert(out == 42U);
    t_emit_u32("result", out);
    return 0;
}
