/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* 16-bit DOS fault handler (CP 2.4), linked only by the 16-bit L2 lane.
 * Compiled without -za: __interrupt, __far and union INTPACK are Watcom
 * extensions. INT 0 (divide error) reports the faulting cs:ip and the load
 * segment, then halts; it never returns, so the divide is not re-executed. */
#include <dos.h>
#include <stdlib.h>
#include "tartarus.h"
#include "t_dos_runtime.h"

static void __interrupt __far t_dos_div0(union INTPACK r)
{
    t_dos_report_fault(r.w.cs, r.w.ip, _psp + 0x10U);
}

void t_dos_fault_install(void)
{
    _dos_setvect(0U, t_dos_div0);
}
