/* Host-parse stub for Watcom's <i86.h> (lint-runtimes only; never compiled
 * into a DOS build). Declares only _disable and _enable used by the DOS
 * interrupt-masking port kit (arch/dos/t_dos_irq.c, CP 9.5, A1). */
#ifndef T_STUB_I86_H
#define T_STUB_I86_H

void _disable(void);
void _enable(void);

#endif
