/* Host-parse stub for Watcom's <dos.h> (lint-runtimes only; never compiled
 * into a DOS build). Declares only what arch/dos/t_dos_fault16.c uses. The
 * lint script defines __interrupt and __far away for the host parse. */
#ifndef T_STUB_DOS_H
#define T_STUB_DOS_H

struct INTPACKW {
    unsigned short gs, fs, es, ds, di, si, bp, sp, bx, dx, cx, ax, ip, cs, flags;
};
union INTPACK {
    struct INTPACKW w;
};

void _dos_setvect(unsigned int intnum, void (*handler)());
extern unsigned int _psp;

#endif
