/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef R21_15_H
#define R21_15_H

#include "tartarus.h"
#include <stddef.h>

/* One record of a table. */
typedef struct r21_15_rec {
    t_u32 key;
    t_u32 value;
} r21_15_rec_t;

/* Copy a record. */
void r21_15_copy(r21_15_rec_t *to, const r21_15_rec_t *from);

/* Shift four values one place up, the first kept. */
void r21_15_shift(t_u32 *values);

/* T_TRUE when the first n bytes of a and b are equal; n is below 1000. */
t_bool r21_15_same(const t_u8 *a, const t_u8 *b, t_u32 n);

#endif
