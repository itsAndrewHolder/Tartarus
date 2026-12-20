/* Host-parse stub for Watcom's <dos.h> (lint-runtimes only; never compiled
 * into a DOS build). Declares only what arch/dos/t_dos_fault16.c and the DOS
 * port kit (arch/dos/t_rt_port.c, CP 8.21c) use. The lint script defines
 * __interrupt and __far away for the host parse. */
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

/* DOS calls (CP 8.21c): the register images intdos and intdosx load. */
struct WORDREGS {
    unsigned short ax, bx, cx, dx, si, di, cflag;
};
struct BYTEREGS {
    unsigned char al, ah, bl, bh, cl, ch, dl, dh;
};
union REGS {
    struct WORDREGS x;
    struct WORDREGS w;
    struct BYTEREGS h;
};
struct SREGS {
    unsigned short es, cs, ss, ds;
};
int intdos(const union REGS *in, union REGS *out);
int intdosx(const union REGS *in, union REGS *out, struct SREGS *seg);
void segread(struct SREGS *seg);

#endif
