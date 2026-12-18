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

/* The key of the record whose bytes are given; len is the record's size. */
t_u32 r21_15_key(const t_u8 *bytes, t_u32 len);

#endif
