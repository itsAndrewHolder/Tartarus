/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 8.21a fixture: runs on the posix lanes only (source_when). It opens a
 * temporary file, writes a byte and ends through t_os_halt with status 0
 * without closing it: t_os_halt closes the handle and prints T_OS_LEAK:1,
 * so every lane gate that runs this program fails with T-L4-HANDLE-LEAK
 * although the program exits 0.
 */
#include "hl.h"
#include "t_os.h"

int main(void)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_u8 b[1];
    t_u32 done = 0U;

    b[0] = (t_u8)t_hl_add(1U, 1U);
    if ((t_os_init(&os) == T_OS_OK) && (t_os_temp_open(&os, &fd) == T_OS_OK)) {
        (void)t_os_write(&os, fd, b, 1U, &done);
        t_emit_u32("t_hl_written", done);
        (void)t_os_halt(&os, (t_u8)0U);
    }
    return 1;
}
