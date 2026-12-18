/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_u8 buf[4] = { 1U, 2U, 3U, 4U };
    t_os_status_t st = t_os_init(&os);
    t_assert(st == T_OS_OK);
    st = d4_13_note(&os, buf, 4U);
    t_assert((st == T_OS_OK) || (st == T_OS_UNSUPPORTED) || (st == T_OS_ERR_IO));
    st = d4_13_open_log(&os, &fd);
    t_assert((st == T_OS_OK) || (st == T_OS_UNSUPPORTED) || (st == T_OS_ERR_IO));
    if (st == T_OS_OK) {
        st = d4_13_close_log(&os, fd);
        t_assert(st == T_OS_OK);
    }
    t_assert(t_os_open_count(&os) == 0U);
    return (t_os_open_count(&os) == 0U) ? 0 : 1;
}
