/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* Runtime output primitives (CP 3.5, Q39). t_rt_write and t_rt_trap are in
 * isolated assembly; each lane links one
 * annotated file: arch/linux/t_rt_asm.x86_64.S, arch/linux/t_rt_asm.sparc.S,
 * arch/leon3/t_rt_asm.sparc.S or arch/dos/t_rt_asm.asm. The printers in
 * include/tartarus_rt_assert.c are their only callers. */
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

/* The printers built on these two, t_rt_print_line and t_rt_report_site,
 * are declared in tartarus.h. */

#endif
