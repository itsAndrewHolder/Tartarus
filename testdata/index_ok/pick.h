/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef PICK_H
#define PICK_H

#include "tartarus.h"

enum { PICK_COUNT = 16 };

/* Two numbers, passed and returned by value. */
typedef struct pick_pair_s {
    t_u32 first;
    t_u32 second;
} pick_pair_t;

/* Entry i of a table of PICK_COUNT, or 0 past its end. */
t_u32 pick_at(t_u32 i);

/* Entry i. The caller keeps i below PICK_COUNT. */
t_u32 pick_known(t_u32 i);

/* The last entry. */
t_u32 pick_last(void);

/* The entry at p.first, or the one at p.second if there is none. */
t_u32 pick_either(pick_pair_t p);

/* Entries i and i + 1 into *out; T_FALSE and no change if out is NULL or one
 * of them does not exist. */
t_bool pick_two(t_u32 i, pick_pair_t *out);

/* The sum of the n entries that at names; one that does not exist counts 0,
 * and so does an at of NULL. The caller keeps n at PICK_COUNT or below. */
t_u32 pick_sum(const t_u32 *at, t_u32 n);

#endif /* PICK_H */
