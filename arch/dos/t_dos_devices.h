/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* DOS device objects (CP 8.21c). Each is an extern volatile object at a
 * fixed address. Open Watcom's wlink has no linker script, so
 * internal/devmap writes, from arch/devices.json, a per-lane object
 * (t_devices_dos16.obj, t_devices_dos32.obj) that only declares each symbol
 * at its address; the lanes link it. C names objects and never turns an
 * integer into a pointer (docs/misra/mechanisms.md, mech-mmio-windows). The
 * 16-bit lane compiles the files that read these objects with -zt0, so the
 * compiler reaches them through their own segment rather than DGROUP. */
#ifndef T_DOS_DEVICES_H
#define T_DOS_DEVICES_H

#include "tartarus_types.h"

/* BIOS timer tick count, low word: 0040:006C on the 16-bit lane, linear
 * 0x46C on the flat lane. IRQ0 increments it about 18.2 times a second. */
extern volatile t_u16 t_bios_tick;

#endif
