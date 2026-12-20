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

t_os_status_t d4_13_close_log(t_os_t *os, t_os_fd_t fd)
{
    return t_os_close(os, fd);
}

t_os_status_t d4_13_note(t_os_t *os, const t_u8 *buf, t_u32 n)
{
    t_os_fd_t log = 0U;
    t_u32 done = 0U;
    t_os_status_t status = d4_13_open_log(os, &log);
    t_os_status_t result = status;
    if (status == T_OS_OK) {
        result = t_os_write(os, log, buf, n, &done);
        status = d4_13_close_log(os, log);
        if (result == T_OS_OK) {
            result = status;
        }
    }
    t_assert((done <= n) ? T_TRUE : T_FALSE);
    return result;
}
