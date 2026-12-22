/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=non_portable profile=c99_strict reason="A C99 slice that calls t_os, so its proof links assembly (CP 9.13d)" */
#include "aba.h"

// Writes a newline to the console.
int main(void)
{
    t_os_t os;
    t_u32 n = 0U;

    if (t_os_init(&os) == T_OS_OK) {
        n = aba_put(&os, (t_os_fd_t)T_OS_STDOUT, 10U);
    }
    t_emit_u32("aba_put", n);
    return (n == 1U) ? 0 : 1;
}
