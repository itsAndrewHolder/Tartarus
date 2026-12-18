/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_os_status_t d4_13_open_log(t_os_t *os, t_os_fd_t *out)
{
    t_os_fd_t fd = 0U;
    t_os_status_t result = t_os_temp_open(os, &fd);
    if (result == T_OS_OK) {
        *out = fd;
    }
    return result;
}
