/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 7.13b fixture: runs on the posix lanes only (source_when) and ends
 * the process through t_os_halt (the C library's _exit) with the status
 * t_tp_status gives, which test_exit expects to be 3. If t_os_halt ever
 * returned, main would return 1 and every lane would report T-TEST-EXIT.
 */
#include "tp.h"
#include "t_os.h"

int main(void)
{
    t_os_t os;
    t_u8 code = t_tp_status(t_tp_add(2U, 3U));

    t_emit_u32("t_tp_status", code);
    if (t_os_init(&os) == T_OS_OK) {
        (void)t_os_halt(&os, code);
    }
    return 1;
}
