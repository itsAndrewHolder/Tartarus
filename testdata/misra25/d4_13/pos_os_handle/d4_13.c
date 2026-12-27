/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_os_status_t d4_13_load(t_os_t *os, t_bytes_t path, t_u8 *buf, t_u32 n, t_u32 *got)
{
    t_os_fd_t fd = 0U;
    t_os_status_t result = t_os_open(os, path, (t_u32)T_OS_FLAG_READ, &fd);

    if (result == T_OS_OK) {
        t_os_status_t closed;

        result = t_os_read(os, fd, buf, n, got);
        closed = t_os_close(os, fd);
        if (result == T_OS_OK) {
            result = closed;
        }
    }
    t_assert(((result != T_OS_OK) || (*got <= n)) ? T_TRUE : T_FALSE);
    return result;
}
