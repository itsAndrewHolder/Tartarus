/* Host-only exit hook for running the UART backend's assertions natively.
 * The real DOS and LEON3 lanes use their own halt and counter routines. */
#include <unistd.h>
#include "tartarus_rt_asm.h"

void t_rt_halt(int code)
{
    _exit(code);
}
