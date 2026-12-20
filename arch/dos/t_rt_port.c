/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * DOS port kit in C (CP 8.21c; it replaces the assembly port kit of CP 3.5
 * and CP 6.10c): COM1 output, the trap, port I/O, program exit and the interrupt
 * vector set, as declared in include/tartarus_rt_asm.h. One file serves both
 * DOS lanes.
 *
 * Port I/O is Open Watcom's inp/outp, which the lanes compile inline with
 * -oi (one in or out instruction each, no library call). The exit and the
 * vector set are DOS INT 21h calls through intdos and intdosx; env=hosted
 * because the file runs on DOS. t_dos_set_vector serves the 16-bit lane's
 * divide-error handler; the flat lane never calls it (t_dos_fault32.c
 * installs nothing). docs/port-kit.md lists the routines each port-kit file
 * calls, and TestPortKit holds every other runtime C file to none.
 *
 * Gate-visible signals are unchanged: t_rt_write sends each byte to COM1
 * after a bounded wait for the transmit holding register, '\n' as "\r\n",
 * and returns n; t_rt_trap writes 13h to the QEMU exit port F4h (the lane's
 * assert exit code), which stops QEMU. Where no exit device answers (DOS on
 * real hardware), t_rt_trap ends the program through DOS with the same code
 * instead of spinning: Tier 0 has no unbounded loop.
 */
#include <conio.h>
#include <dos.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"

enum { T_COM1_DATA = 0x3F8, T_COM1_LSR = 0x3FD, T_COM1_LSR_THRE = 0x20 };
enum { T_QEMU_EXIT_PORT = 0xF4, T_QEMU_TRAP_CODE = 0x13 };
enum { T_DOS_FN_EXIT = 0x4C, T_DOS_FN_SET_VECTOR = 0x25 };

/* One byte to COM1 after a bounded wait for the transmit holding register
 * (at most 65535 polls, as the assembly's loop did); the byte goes out even
 * when the wait runs out. */
static void com1_tx(t_u8 c)
{
    t_u16 spin;
    for (spin = 0U; spin < 0xFFFFU; ++spin) {
        if ((inp(T_COM1_LSR) & (unsigned)T_COM1_LSR_THRE) != 0U) {
            break;
        }
    }
    (void)outp(T_COM1_DATA, c);
}

/* One character, '\n' as "\r\n". */
static void com1_putc(char c)
{
    if (c == '\n') {
        com1_tx((t_u8)'\r');
    }
    com1_tx((t_u8)c);
}

t_isys t_rt_write(t_irt fd, const char *buf, t_usys n)
{
    t_usys i;
    (void)fd;
    /* As the assembly: no NULL check and no t_assert (the assert printer
     * calls this function; the printers never pass NULL). */
    for (i = 0UL; i < n; ++i) {
        com1_putc(buf[i]);
    }
    return (t_isys)n;
}

void t_rt_trap(void)
{
    (void)outp(T_QEMU_EXIT_PORT, T_QEMU_TRAP_CODE);
    t_dos_exit((t_irt)T_QEMU_TRAP_CODE);
}

t_u8 t_port_in8(t_urt port)
{
    return (t_u8)(inp(port) & 0xFFU);
}

void t_port_out8(t_urt port, t_urt value)
{
    (void)outp(port, value & 0xFFU);
}

/* DOS function 4Ch ends the program; it does not return. */
void t_dos_exit(t_irt code)
{
    union REGS r;
    r.h.ah = (unsigned char)T_DOS_FN_EXIT;
    r.h.al = (unsigned char)((unsigned)code & 0xFFU);
    (void)intdos(&r, &r);
}

/* DOS function 25h: vector n -> seg:off. */
void t_dos_set_vector(t_urt n, t_urt seg, t_urt off)
{
    union REGS r;
    struct SREGS sr;
    segread(&sr);
    sr.ds = (unsigned short)(seg & 0xFFFFU);
    r.h.ah = (unsigned char)T_DOS_FN_SET_VECTOR;
    r.h.al = (unsigned char)(n & 0xFFU);
    r.w.dx = (unsigned short)(off & 0xFFFFU);
    (void)intdosx(&r, &r, &sr);
}
