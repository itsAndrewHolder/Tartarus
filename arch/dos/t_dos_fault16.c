/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/* 16-bit DOS fault handler (CP 2.4), linked only by the 16-bit L2 lane.
 * Compiled without -za: __interrupt, __far and union INTPACK are Watcom
 * extensions (the ISR entry and iret convention), the lane's one recorded
 * extension file. INT 0 (divide error) reports the faulting cs:ip and the
 * load segment, then halts; it never returns, so the divide is not
 * re-executed. env=hosted: it reads Watcom's _psp and sets the vector
 * through DOS, by the port kit's t_dos_set_vector (CP 6.10c) rather than
 * Watcom's _dos_setvect. */
#include <dos.h>
#include <stdlib.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"
#include "t_dos_runtime.h"

static void __interrupt __far t_dos_div0(union INTPACK r)
{
    t_dos_report_fault(r.w.cs, r.w.ip, _psp + 0x10U);
}

void t_dos_fault_install(void)
{
    void (__interrupt __far *const handler)(union INTPACK) = &t_dos_div0;
    t_dos_set_vector(0U, FP_SEG(handler), FP_OFF(handler));
}
