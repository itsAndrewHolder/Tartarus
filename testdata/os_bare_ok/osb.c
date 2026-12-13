/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=static compliance=portable */
#include "osb.h"

t_os_status_t os_bare_ok_roundtrip(t_os_t *os)
{
    static const t_u8 text[5] = { 0x68U, 0x65U, 0x6CU, 0x6CU, 0x6FU };
    t_os_fd_t fd = 0U;
    t_u32 done = 0U;
    t_u32 pos = 1U;
    t_os_status_t st = t_os_temp_open(os, &fd);

    if (st == T_OS_OK) {
        st = t_os_write(os, fd, text, 5U, &done);
        if ((st == T_OS_OK) && (done != 5U)) {
            st = T_OS_ERR_IO;
        }
        if (st == T_OS_OK) {
            st = t_os_seek(os, fd, 0, T_OS_SEEK_SET, &pos);
        }
        if (st == T_OS_OK) {
            t_u8 back[5] = { 0U, 0U, 0U, 0U, 0U };
            t_u32 k;
            st = t_os_read(os, fd, back, 5U, &done);
            for (k = 0U; (st == T_OS_OK) && (k < 5U); ++k) {
                if ((done != 5U) || (back[k] != text[k])) {
                    st = T_OS_ERR_IO;
                }
            }
        }
        if (t_os_close(os, fd) != T_OS_OK) {
            st = T_OS_ERR_IO;
        }
    }
    t_assert(((st != T_OS_OK) || (pos == 0U)) ? T_TRUE : T_FALSE);
    return st;
}
