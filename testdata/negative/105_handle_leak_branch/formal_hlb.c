/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "hlb.h"

/*
 * CBMC proof for the CP 8.21a fixture. On the posix backend, L5's model OS
 * lets the temporary file open, and n above 1 returns with it still open:
 * the balance check at the program end fails with T-L5-HANDLE-LEAK.
 */
int main(void)
{
    t_os_t os;
    t_os_status_t st;

    t_assert((t_os_init(&os) == T_OS_OK) ? T_TRUE : T_FALSE);
    st = t_hlb_probe(&os, t_nondet_u32());
    t_assert((st != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    t_assert((t_hlb_add(2U, 3U) == 5U) ? T_TRUE : T_FALSE);
    return 0;
}
