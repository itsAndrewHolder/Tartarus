/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * t_rt_halt for the LEON3 lane (CP 7.12; include/tartarus_rt_asm.h), the
 * halt of the core/t_os uart backend. Linked only when a selected source
 * calls t_rt_halt. It ends the program as a return from main does (CP 9.13h:
 * t_leon3_finish in leon3_runtime.c).
 */
#include "tartarus.h"
#include "tartarus_rt_asm.h"
#include "t_leon3_runtime.h"

void t_rt_halt(t_irt code)
{
    t_leon3_finish(code);
}
