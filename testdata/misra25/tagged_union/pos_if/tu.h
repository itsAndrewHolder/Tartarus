/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TU_H
#define TU_H

#include "tartarus.h"

/* Tagged variant with a t_u16 discriminant tag. */
typedef struct {
    t_u16 tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_var16_t;

/* Populate and read a tagged variant through if-guarded branches. */
t_u32 tu_run(t_u32 sel, t_u32 x);

#endif
