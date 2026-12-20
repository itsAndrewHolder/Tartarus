/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "hlb.h"

t_u32 t_hlb_add(t_u32 a, t_u32 b)
{
    return t_wrap_add_u32(a, b);
}

t_os_status_t t_hlb_probe(t_os_t *os, t_u32 n)
{
    t_os_fd_t fd = 0U;
    t_u8 b[1];
    t_u32 done = 0U;
    t_os_status_t st;

    b[0] = 0U;
    st = t_os_temp_open(os, &fd);
    if (st == T_OS_OK) {
        if (n > 1U) {
            st = T_OS_ERR_ARG; /* the error path never closes fd */
        } else {
            st = t_os_write(os, fd, b, n, &done);
            (void)t_os_close(os, fd);
        }
    }
    t_assert((done <= n) ? T_TRUE : T_FALSE);
    return st;
}
