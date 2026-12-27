/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_threads_status_t d4_13_both(t_threads_pool_t *pool, t_threads_entry_t one, t_threads_entry_t two)
{
    t_u32 first = 0U;
    t_u32 second = 0U;
    t_threads_status_t result = t_threads_start(pool, one, NULL, &first);

    if (result == T_THREADS_OK) {
        t_threads_status_t joined;

        result = t_threads_start(pool, two, NULL, &second);
        if (result == T_THREADS_OK) {
            result = t_threads_join(pool, second);
        }
        joined = t_threads_join(pool, first);
        t_assert((first != second) ? T_TRUE : T_FALSE);
        if (result == T_THREADS_OK) {
            result = joined;
        }
    }
    return result;
}
