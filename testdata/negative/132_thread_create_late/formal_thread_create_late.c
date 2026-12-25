/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "thread_create_late.h"

/*
 * CBMC proof of t_threads_start, once per backend variant, over the model OS,
 * which may refuse the thread or the join. Not shown: the worker, which does
 * nothing in that model. The fault of this fixture is where the thread is created, and no
 * proof can see that.
 */
int main(void)
{
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        const t_u32 create = t_nondet_u32() & 1U;
        const t_u32 join = t_nondet_u32() & 1U;

        /* The status is good only when the system refused nothing. */
        t_model_threads(create, join);
        t_assert(((t_threads_start() == T_OS_OK) == ((create == 0U) && (join == 0U))) ? T_TRUE
                                                                                     : T_FALSE);
    } else {
        t_assert((t_threads_start() == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    }
    return 0;
}
