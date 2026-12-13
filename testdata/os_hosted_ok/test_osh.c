/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/*
 * CP 7.12 fixture test, run on SPARC user (posix backend: the C library's
 * _exit) and DOS (uart backend: t_rt_halt).
 * The posix backend must round-trip the temporary file; the uart backend
 * must refuse it. Then t_os_halt(&os, 0) ends the program with status 0:
 * if it ever returned, main would return 1 and the lane would fail.
 */
#include "osh.h"

int main(void)
{
    t_os_t os;
    t_os_status_t st;
    t_os_status_t want = T_OS_OK;

    if (t_os_init(&os) != T_OS_OK) {
        t_emit_u32("os_hosted_ok_init", 1U);
    }
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        want = T_OS_UNSUPPORTED;
    }
    st = os_hosted_ok_roundtrip(&os);
    t_emit_u32("os_hosted_ok_roundtrip_ok", (st == want) ? 1U : 0U);
    if (st == want) {
        (void)t_os_halt(&os, 0U);
    }
    t_emit_u32("os_hosted_ok_after_halt", 1U);
    return 1;
}
