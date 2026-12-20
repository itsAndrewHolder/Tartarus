/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TU_H
#define TU_H

#include "tartarus.h"

/* Discriminant tag selecting the active member. */
typedef enum {
    TU_TAG_U32 = 0,
    TU_TAG_I32 = 1
} tu_tag_t;

/* Tagged-variant struct pairing a tag and payload union. */
typedef struct {
    tu_tag_t tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_var_t;

/* Store a payload member without updating the tag in the same compound statement. */
t_u32 tu_run(t_u32 x);

#endif
