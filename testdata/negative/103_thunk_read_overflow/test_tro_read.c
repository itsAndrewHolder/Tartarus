/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 7.13c fixture, the defect: runs on the posix lanes only (source_when)
 * and asks the OS for 64 bytes of /dev/zero into an 8-byte buffer, through
 * core/t_os's OS-call seam. With the C library behind the seam
 * AddressSanitizer's own interceptor of read sees it; with the assembly
 * thunk behind it (check --lane-profile testdata/lane_all_thunk) only the
 * system-call hooks the sanitizer gates put around the thunk do. It ends
 * through t_os_sys_exit, so a build without a sanitizer does not return
 * through the frame the 56 extra bytes were written over.
 */
#include "tro.h"
#include "t_os_sys.h"

int main(void)
{
    static const char path[10] = "/dev/zero";
    t_u8 small[8] = { 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U };
    long got = -1L;
    long fd = t_os_sys_open(path, 0, 0U);

    if (fd >= 0L) {
        got = t_os_sys_read((t_i32)fd, small, 64U);
        (void)t_os_sys_close((t_i32)fd);
    }
    t_emit_u32("t_tro_read_sum", t_tro_sum(small, 8U));
    t_emit_u32("t_tro_read_64", (got == 64L) ? 1U : 0U);
    t_os_sys_exit(0);
    return 1;
}
