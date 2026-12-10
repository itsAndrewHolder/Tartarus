/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * t_rt_halt for the DOS lanes (CP 7.12; include/tartarus_rt_asm.h), the
 * halt of the core/t_os uart backend. Linked only when a selected source
 * calls t_rt_halt. It ends the program as a return from main does in
 * tartarus_dos_runtime.c: the exit marker on COM1 through the shared
 * printer, then the QEMU exit port (0x10 for status 0, 0x11 otherwise) and
 * the DOS exit (INT 21h/4Ch) with code, both through the port kit.
 */
#include "tartarus.h"
#include "tartarus_rt_asm.h"

enum { T_DOS_QEMU_EXIT_PORT = 0xF4 };
enum { T_DOS_QEMU_PASS = 0x10, T_DOS_QEMU_FAIL = 0x11 };

void t_rt_halt(int code)
{
    t_rt_print_line(1, "T_DOS_EXIT", "", ":", (unsigned long)(unsigned int)code, NULL);
    t_port_out8((unsigned int)T_DOS_QEMU_EXIT_PORT,
                (code == 0) ? (unsigned int)T_DOS_QEMU_PASS : (unsigned int)T_DOS_QEMU_FAIL);
    t_dos_exit(code);
}
