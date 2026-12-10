/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/* Private declarations for the Layer 3 LEON3 runtime (CP 0.13): symbols the
 * runtime calls but the slice (main) or crt0.S (_leon3_halt) defines. The
 * register blocks and cycles.c's start routine are in t_leon3_regs.h. */
#ifndef T_LEON3_RUNTIME_H
#define T_LEON3_RUNTIME_H

/* The slice's test entry point; returns the slice's exit code. */
int main(void);

/* Defined in crt0.S: stops the CPU; never returns. */
void _leon3_halt(void);

#endif
