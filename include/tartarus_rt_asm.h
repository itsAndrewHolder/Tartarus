/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* Runtime output primitives (CP 3.5, Q39; CP 6.10c). t_rt_write and
 * t_rt_trap are in isolated assembly where neither C nor the toolchain
 * reaches the instruction (a system call): the Linux CPU's generated
 * arch/linux/t_os_sys.<cpu>.S (CP 8.21b). Elsewhere they are C: on the
 * bare-metal LEON3 lane arch/leon3/leon3_runtime.c (the APBUART is a
 * memory-mapped object), on DOS the port kit arch/dos/t_rt_port.c (CP 8.21c:
 * Open Watcom's inp/outp intrinsics and DOS calls). The printers in
 * include/tartarus_rt_assert.c and the DOS runtime's COM1 printer call
 * them. */
#ifndef TARTARUS_RT_ASM_H
#define TARTARUS_RT_ASM_H

#include <tartarus_types.h>
#include <tartarus_sys.h>

/* Writes up to n bytes of buf to the lane's console (Linux: file descriptor
 * fd; DOS COM1 and the LEON3 APBUART ignore fd and send '\n' as "\r\n").
 * Returns how many bytes of buf were consumed (a '\n' sent as "\r\n" counts
 * once), or a negative value on error. The assembly entry points take the
 * lane's C int and long (t_irt and t_isys, tartarus_sys.h, CP 8.13). */
t_isys t_rt_write(t_irt fd, const char *buf, t_usys n);

/* Ends the program on a trap; never returns. Linux: an illegal instruction
 * (SIGILL); DOS: QEMU exit port 0xF4 with code 0x13; LEON3: t_leon3_halt. */
void t_rt_trap(void);

/* Ends the program with exit status code on a UART lane (CP 7.12, the
 * core/t_os uart backend's halt); never returns. It prints the lane's own
 * exit marker, as a return from main does, then stops: DOS
 * "T_DOS_EXIT:<code>" and the QEMU exit port (arch/dos/t_os_uart.c),
 * LEON3 "T_LEON3_EXIT:<code>" and t_leon3_halt (arch/leon3/t_os_uart.c).
 * Linked only into a program that calls it; the Linux lanes have none
 * (their halt is the C library's _exit). */
void t_rt_halt(t_irt code);

/* Writes "<head><name><sep><value>[: <tail>]\n" to fd from a bounded stack
 * buffer (512 bytes; head and name stop at byte 448 so value and ": " always
 * fit, the rest is truncated, the '\n' is kept), continuing partial writes for
 * at most 64 write calls. A negative value is printed as its magnitude after a
 * sep ending in '-'; a null tail prints no ": <tail>". Defined in
 * include/tartarus_rt_assert.c; its fd and value keep the lane's int and long
 * (CP 8.13: no code growth on any lane). t_rt_report_site is in tartarus.h. */
void t_rt_print_line(t_irt fd, const char *head, const char *name, const char *sep,
                     t_usys value, const char *tail);

/* DOS port kit (CP 6.10c; C since CP 8.21c, arch/dos/t_rt_port.c): the DOS
 * runtime's only hardware and DOS access. No other runtime C file calls
 * Watcom's outp/inp/intdos/_dos_setvect (TestPortKit).
 * Read a byte from an I/O port. */
t_u8 t_port_in8(t_urt port);
/* Write the low byte of value to an I/O port. */
void t_port_out8(t_urt port, t_urt value);
/* End the program with DOS exit code code (INT 21h/4Ch); does not return. */
void t_dos_exit(t_irt code);
/* Set interrupt vector n to seg:off (INT 21h/25h); 16-bit DOS lane only. */
void t_dos_set_vector(t_urt n, t_urt seg, t_urt off);
/* Mask/unmask hardware interrupts on single-core DOS (CP 9.5, A1, arch/dos/t_dos_irq.c).
 * Assumes IF == 1 on entry (Open Watcom exposes no FLAGS-read intrinsic); unsafe from ISRs. */
void t_dos_irq_disable(void);
void t_dos_irq_enable(void);

#endif
