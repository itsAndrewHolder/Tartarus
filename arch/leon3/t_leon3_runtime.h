/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/* Private declarations for the Layer 3 LEON3 runtime (CP 0.13): symbols the
 * runtime calls but the slice (main) or crt0.S (t_leon3_halt,
 * t_leon3_enable_traps) defines. The
 * register blocks and cycles.c's start routine are in t_leon3_regs.h. */
#ifndef T_LEON3_RUNTIME_H
#define T_LEON3_RUNTIME_H

#include <tartarus_sys.h>

/* The slice's test entry point; returns the slice's exit code. */
int main(void);

/* Defined in crt0.S: stops the CPU; never returns. */
void t_leon3_halt(void);

/* CP 9.13h: every end of a program, a return from main and t_rt_halt alike:
 * prints "T_LEON3_EXIT:<code>" and stops the CPU; never returns. The gate puts
 * a random word in the marker's place, so its text stands in the program once,
 * here. */
void t_leon3_finish(t_irt code);

/* Defined in crt0.S (CP 8.21c, v0.4.1 grill-me B8): sets PSR.ET. The entry
 * leaves traps off; C calls this once static storage is set up, and the
 * fatal-trap report calls it after crt0 has switched to the trap stack. */
void t_leon3_enable_traps(void);

#endif
