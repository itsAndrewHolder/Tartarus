/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* LEON3 device register blocks and linker symbols (CP 6.10c). Each block is
 * an extern volatile object that arch/leon3/leon3.ld places at the device's
 * address, so C names objects and never turns an integer into a pointer
 * (docs/misra/mechanisms.md, mech-mmio-windows). Private to the LEON3
 * runtime (leon3_runtime.c, which starts the timer) and timing counter
 * (cycles.c, which reads it). */
#ifndef T_LEON3_REGS_H
#define T_LEON3_REGS_H

#include "tartarus_types.h"

/* GRLIB APBUART register block: data, status, control (0x80000100). */
struct t_leon3_apbuart {
    t_u32 data;
    t_u32 status;
    t_u32 ctrl;
};
extern volatile struct t_leon3_apbuart t_leon3_apbuart0;

/* GRLIB GPTIMER timer unit: counter value, reload value, control
 * (timer 1 at 0x80000310). */
struct t_leon3_gptimer_unit {
    t_u32 value;
    t_u32 reload;
    t_u32 ctrl;
};
extern volatile struct t_leon3_gptimer_unit t_leon3_gptimer1;

/* .bss as words, and its size in words (leon3.ld). */
extern t_u32 t_leon3_bss[];
extern const t_u32 t_leon3_bss_words;

#endif
