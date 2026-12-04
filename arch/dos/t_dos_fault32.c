/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* 32-bit DOS/32A lane (CP 2.4): no fault handler. DOS/32A runs in protected
 * mode with no real-mode vectors to hook, so a fault in this lane is reported
 * as unlocated by the host (T-L2-DOS-CRASH). */
#include "tartarus.h"
#include "t_dos_runtime.h"

void t_dos_fault_install(void)
{
    return;
}
