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

/* Watcom's FP_SEG and FP_OFF (from <i86.h>) split a far pointer; for the
 * host parse they are declared as functions of the handler type. */
unsigned int FP_SEG(void (*const handler)(union INTPACK));
unsigned int FP_OFF(void (*const handler)(union INTPACK));
extern unsigned int _psp;

#endif
