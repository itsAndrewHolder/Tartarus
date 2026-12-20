/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <unistd.h>
#include "t_os.h"

t_u32 t_os_pid_known(void)
{
    return (getpid() > 0) ? 1U : 0U;
}
