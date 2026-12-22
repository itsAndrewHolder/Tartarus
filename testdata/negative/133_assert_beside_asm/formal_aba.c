/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=non_portable profile=c99_strict reason="A C99 slice that calls t_os, so its proof links assembly (CP 9.13d)" */
#include "aba.h"

// The write can succeed, so the assertion below can be false.
int main(void)
{
    t_os_t os;
    t_u32 n = 0U;

    if (t_os_init(&os) == T_OS_OK) {
        n = aba_put(&os, 1U, t_nondet_u32());
    }
    t_assert((n == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
