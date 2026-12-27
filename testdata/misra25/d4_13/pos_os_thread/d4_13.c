/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_os_status_t t_threads_init(t_os_entry_t entry)
{
    t_os_thread_t th;
    t_os_status_t result = t_os_thread_create(16384U, entry, NULL, &th);

    if (result == T_OS_OK) {
        t_os_status_t joined;

        result = t_os_thread_set_class(&th, 0U, T_FALSE);
        joined = t_os_thread_join(&th);
        t_assert(((joined != T_OS_OK) || !th.live) ? T_TRUE : T_FALSE);
        if (result == T_OS_OK) {
            result = joined;
        }
    }
    return result;
}
