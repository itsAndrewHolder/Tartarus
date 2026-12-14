/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R19_3_H
#define R19_3_H

#include "tartarus.h"

/* Discriminant tag selecting the active union member. */
typedef enum {
    R19_3_TAG_U32 = 0,
    R19_3_TAG_I32 = 1
} r19_3_tag_t;

/* Tagged variant pairing a discriminant with its payload union. */
typedef struct {
    r19_3_tag_t tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} r19_3_variant_t;

/* Populate and read a tagged union through both if-checks and switch. */
t_u32 r19_3_run(t_u32 sel, t_u32 x);

#endif
