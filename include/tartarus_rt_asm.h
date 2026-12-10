/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* Runtime output primitives (CP 3.5, Q39; CP 6.10c). t_rt_write and
 * t_rt_trap are in isolated assembly where C has no syntax for the
 * instruction (a system call or port I/O): arch/linux/t_rt_asm.x86_64.S,
 * arch/linux/t_rt_asm.sparc.S or arch/dos/t_rt_asm.asm. On the bare-metal
 * LEON3 lane they are C (arch/leon3/leon3_runtime.c: the APBUART is a
 * memory-mapped object). The printers in include/tartarus_rt_assert.c and
 * the DOS runtime's COM1 printer call them. */
#ifndef TARTARUS_RT_ASM_H
#define TARTARUS_RT_ASM_H

#include <tartarus_types.h>

/* Writes up to n bytes of buf to the lane's console (Linux: file descriptor
 * fd; DOS COM1 and the LEON3 APBUART ignore fd and send '\n' as "\r\n").
 * Returns how many bytes of buf were consumed (a '\n' sent as "\r\n" counts
 * once), or a negative value on error. */
long t_rt_write(int fd, const char *buf, unsigned long n);

/* Ends the program on a trap; never returns. Linux: an illegal instruction
 * (SIGILL); DOS: QEMU exit port 0xF4 with code 0x13; LEON3: _leon3_halt. */
void t_rt_trap(void);

/* Ends the program with exit status code on a UART lane (CP 7.12, the
 * core/t_os uart backend's halt); never returns. It prints the lane's own
 * exit marker, as a return from main does, then stops: DOS
 * "T_DOS_EXIT:<code>" and the QEMU exit port (arch/dos/t_os_uart.c),
 * LEON3 "T_LEON3_EXIT:<code>" and _leon3_halt (arch/leon3/t_os_uart.c).
 * Linked only into a program that calls it; the Linux lanes have none
 * (their halt is the C library's _exit). */
void t_rt_halt(int code);

/* The printers built on these two, t_rt_print_line and t_rt_report_site,
 * are declared in tartarus.h. */

/* DOS port kit (CP 6.10c, arch/dos/t_rt_asm.asm): the DOS runtime's only
 * hardware and DOS access, in place of Watcom's outp/inp/exit/_dos_setvect.
 * Read a byte from an I/O port. */
unsigned char t_port_in8(unsigned int port);
/* Write the low byte of value to an I/O port. */
void t_port_out8(unsigned int port, unsigned int value);
/* End the program with DOS exit code code (INT 21h/4Ch); never returns. */
void t_dos_exit(int code);
/* Set interrupt vector n to seg:off (INT 21h/25h); 16-bit DOS lane only. */
void t_dos_set_vector(unsigned int n, unsigned int seg, unsigned int off);

#endif
