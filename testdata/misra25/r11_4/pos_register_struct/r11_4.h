/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R11_4_H
#define R11_4_H

#include "tartarus.h"
#include <stddef.h>

struct r11_4_registers {
    t_u32 status;
};
extern volatile struct r11_4_registers r11_4_regs;

/* Read a sample value. */
t_u32 r11_4_read(t_u32 mask);

#endif
