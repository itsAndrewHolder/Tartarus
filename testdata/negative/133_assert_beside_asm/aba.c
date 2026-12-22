/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=non_portable profile=c99_strict reason="A C99 slice that calls t_os, so its proof links assembly (CP 9.13d)" */
#include "aba.h"

// The write goes through core/t_os, whose system calls are assembly.
t_u32 aba_put(const t_os_t *os, t_os_fd_t fd, t_u32 v)
{
    t_u8 b[1];
    t_u32 done = 0U;

    t_assert((os != NULL) ? T_TRUE : T_FALSE);
    b[0] = (t_u8)(v & 0xFFU);
    (void)t_os_write(os, fd, b, 1U, &done);
    return done;
}
