/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TU_H
#define TU_H

#include "tartarus.h"

/* Enum discriminant tag selecting the active union member. */
typedef enum {
    TU_TAG_U32 = 0,
    TU_TAG_I32 = 1
} tu_tag_t;

/* Tagged variant with an enum tag. */
typedef struct {
    tu_tag_t tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_var_t;

/* Tagged variant with a t_u8 tag. */
typedef struct {
    t_u8 tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_byte_var_t;

/* Populate and read tagged variants through switch statements. */
t_u32 tu_run(t_u32 sel, t_u32 x);

#endif
