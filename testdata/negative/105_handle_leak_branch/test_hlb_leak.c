/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 8.21a fixture: runs on the posix lanes only (source_when). The first
 * probe writes and closes; the second takes the error path, which leaves
 * its file open. t_os_halt then prints T_OS_LEAK:1, so every lane gate that
 * runs this program fails with T-L4-HANDLE-LEAK although it exits 0.
 */
#include "hlb.h"

int main(void)
{
    t_os_t os;

    if (t_os_init(&os) == T_OS_OK) {
        t_emit_u32("t_hlb_probe_1", (t_u32)t_hlb_probe(&os, 1U));
        t_emit_u32("t_hlb_probe_2", (t_u32)t_hlb_probe(&os, 2U));
        (void)t_os_halt(&os, (t_u8)0U);
    }
    return 1;
}
