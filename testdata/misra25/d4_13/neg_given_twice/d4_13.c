/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_os_status_t d4_13_save(t_os_t *os, const t_u8 *buf, t_u32 n)
{
    t_os_fd_t fd = 0U;
    t_u32 done = 0U;
    t_os_status_t result = t_os_temp_open(os, &fd);

    if (result == T_OS_OK) {
        t_os_status_t closed;

        result = t_os_write(os, fd, buf, n, &done);
        if (result != T_OS_OK) {
            (void)t_os_close(os, fd);
        }
        t_assert((done <= n) ? T_TRUE : T_FALSE);
        closed = t_os_close(os, fd);
        if (result == T_OS_OK) {
            result = closed;
        }
    }
    return result;
}
