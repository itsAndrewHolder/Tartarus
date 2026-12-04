/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/* Private declarations for the Layer 2 DOS runtime (CP 0.13): symbols the
 * runtime calls but the slice under test defines. */
#ifndef T_DOS_RUNTIME_H
#define T_DOS_RUNTIME_H

/* The slice's main(), renamed by the DOS lane with -dmain=t_dos_user_main.
 * Returns the slice's exit code. */
int t_dos_user_main(void);

#endif
