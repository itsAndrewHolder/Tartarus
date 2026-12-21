#ifndef TARTARUS_ARCH_H
#define TARTARUS_ARCH_H

#include "tartarus.h"

/* The target HAL supplies these hooks (tests supply a mock). Save disables
 * local interrupts and returns the previous mask. Restore in LIFO order.
 * Relax hints to the CPU while waiting and must leave the mask intact. */
t_u32 t_arch_irq_disable_save(void);
void t_arch_irq_restore(t_u32 state);
void t_arch_cpu_relax(void);

#endif
