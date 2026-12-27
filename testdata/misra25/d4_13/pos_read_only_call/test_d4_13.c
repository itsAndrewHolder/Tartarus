/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    static const t_u8 data[2] = { 1U, 2U };
    t_os_t os;
    t_os_status_t st;

    t_assert(t_os_init(&os) == T_OS_OK);
    st = d4_13_save(&os, data, 2U);
    t_assert((st == T_OS_OK) || (st == T_OS_UNSUPPORTED) || (st == T_OS_ERR_IO));
    t_assert(t_os_fini(&os) == T_OS_OK);
    return 0;
}
