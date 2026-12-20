/* Host-parse stub for Watcom's <conio.h> (lint-runtimes only; never compiled
 * into a DOS build). Declares only the port I/O routines the DOS port kit
 * calls (arch/dos/t_rt_port.c, arch/dos/cycles.c, CP 8.21c); in the DOS
 * build #pragma intrinsic makes each one in or out instruction. */
#ifndef T_STUB_CONIO_H
#define T_STUB_CONIO_H

unsigned int inp(unsigned int port);
unsigned int outp(unsigned int port, unsigned int value);

#endif
