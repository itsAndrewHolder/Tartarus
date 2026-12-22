/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "thread_create_late.h"

int main(void)
{
    t_os_status_t expected = T_OS_OK;
    t_os_status_t status = t_threads_start();

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        expected = T_OS_UNSUPPORTED;
    }
    t_assert((status == expected) ? T_TRUE : T_FALSE);
    return (status == expected) ? 0 : 1;
}
