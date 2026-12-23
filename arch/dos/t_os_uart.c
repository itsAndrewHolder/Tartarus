/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * t_rt_halt for the DOS lanes (CP 7.12; include/tartarus_rt_asm.h), the
 * halt of the core/t_os uart backend. Linked only when a selected source
 * calls t_rt_halt. It ends the program as a return from main does (CP 9.13h:
 * t_dos_finish in tartarus_dos_runtime.c), but for the two stack canaries: they
 * stand in the frame of the runtime's main, which cannot be seen from here.
 */
#include "tartarus.h"
#include "tartarus_rt_asm.h"
#include "t_dos_runtime.h"

void t_rt_halt(t_irt code)
{
    t_dos_finish(code, T_TRUE);
}
