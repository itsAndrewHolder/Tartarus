/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * t_rt_halt for the LEON3 lane (CP 7.12; include/tartarus_rt_asm.h), the
 * halt of the core/t_os uart backend. Linked only when a selected source
 * calls t_rt_halt. It ends the program as a return from main does in
 * leon3_runtime.c: the exit marker on the APBUART through the shared
 * printer, then _leon3_halt (crt0.S).
 */
#include "tartarus.h"
#include "tartarus_rt_asm.h"
#include "t_leon3_runtime.h"

void t_rt_halt(int code)
{
    t_rt_print_line(1, "T_LEON3_EXIT", "", ":", (unsigned long)(unsigned int)code, NULL);
    _leon3_halt();
}
