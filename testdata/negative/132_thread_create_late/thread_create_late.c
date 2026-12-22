/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "thread_create_late.h"

static void *late_worker(void *arg)
{
    return arg;
}

static t_os_status_t late_create(t_os_thread_t *thread)
{
    static const t_os_entry_t entry = { &late_worker };

    return t_os_thread_create(32768U, entry, NULL, thread);
}

t_os_status_t t_threads_start(void)
{
    t_os_thread_t thread = { 0 };
    t_os_status_t status = late_create(&thread);

    if (status == T_OS_OK) {
        status = t_os_thread_join(&thread);
    }
    return status;
}
