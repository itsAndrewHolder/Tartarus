/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    static const t_u8 none[4] = { 0x6EU, 0x6FU, 0x6EU, 0x65U };
    t_bytes_t path = { NULL, 4U };
    t_os_t os;
    t_u8 buf[4] = { 0U };
    t_u32 got = 0U;

    t_assert(t_os_init(&os) == T_OS_OK);
    path.ptr = none;
    t_assert(d4_13_load(&os, path, buf, 4U, &got) != T_OS_OK);
    t_assert(t_os_fini(&os) == T_OS_OK);
    return 0;
}
