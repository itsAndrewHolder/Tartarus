/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef D4_8_H
#define D4_8_H

#include "tartarus.h"

/* A boxed sample: callers supply the storage. */
struct d4_8_box_s {
    t_i32 value;
};

/* The name callers use for a box. */
typedef struct d4_8_box_s d4_8_box_t;

/* Store value in box; box must not be NULL. */
void d4_8_set(d4_8_box_t *box, t_i32 value);

/* Read the value stored in box; box must not be NULL. */
t_i32 d4_8_get(const d4_8_box_t *box);

/* Store value in box and read it back; box must not be NULL. */
t_i32 d4_8_roundtrip(d4_8_box_t *box, t_i32 value);

/* Size in bytes of one box, for callers that reserve storage. */
t_u32 d4_8_box_size(void);

#endif
