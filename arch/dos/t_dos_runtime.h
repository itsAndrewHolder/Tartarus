/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/* Private declarations for the Layer 2 DOS runtime (CP 0.13): symbols the
 * runtime calls but the slice under test defines. */
#ifndef T_DOS_RUNTIME_H
#define T_DOS_RUNTIME_H

#include <tartarus_sys.h>

/* The slice's main(), renamed by the DOS lane with -dmain=t_dos_user_main.
 * Returns the slice's exit code (main's int, the lane's t_irt). */
t_irt t_dos_user_main(void);

/* CP 9.13h: every end of a program, a return from main and t_rt_halt alike.
 * Prints "T_DOS_CANARY_CORRUPT" when stack_ok is T_FALSE or a guard around the
 * scratch buffer is damaged, else "T_DOS_EXIT:<code>", and stops QEMU and the
 * program; never returns. The gate puts a random word in the marker's place,
 * so its text stands in the program once, here. */
void t_dos_finish(t_irt code, t_bool stack_ok);

/* CP 2.4: installs the CPU fault handlers. The DOS lane links the 16-bit
 * handler (t_dos_fault16.c) or the 32-bit no-op (t_dos_fault32.c); the lane
 * picks the file, so no conditional directive is needed. */
void t_dos_fault_install(void);

/* CP 2.4: prints "T_DOS_FAULT:DIV_BY_ZERO cs=XXXX ip=XXXX base=XXXX" on COM1
 * and halts QEMU with code 0x12. base is the load segment (PSP + 0x10), so the
 * host maps cs - base onto the wlink map's segments. */
void t_dos_report_fault(t_urt cs, t_urt ip, t_urt base);

#endif
