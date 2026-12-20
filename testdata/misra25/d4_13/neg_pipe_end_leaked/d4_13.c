/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_os_status_t d4_13_relay(t_os_t *os, const t_u8 *buf, t_u32 n)
{
    t_os_fd_t rd = 0U;
    t_os_fd_t wr = 0U;
    t_u32 done = 0U;
    t_os_status_t result = t_os_pipe(os, &rd, &wr);
    if (result == T_OS_OK) {
        result = t_os_write(os, wr, buf, n, &done);
    }
    if (result == T_OS_OK) {
        result = t_os_close(os, rd);
    }
    t_assert((done <= n) ? T_TRUE : T_FALSE);
    return result;
}
