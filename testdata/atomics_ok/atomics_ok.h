/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef ATOMICS_OK_H
#define ATOMICS_OK_H

#include "tartarus.h"
#include "t_atomic.h"

/* Caller-owned mailbox: one value handed to a reader behind a ready flag. */
typedef struct atomics_ok_box_s {
    t_u32 data;
    t_atomic_u32 ready;
} atomics_ok_box;

/* Empty the mailbox before it is shared. */
void atomics_ok_init(atomics_ok_box *box);

/* Store v and mark the mailbox ready. */
void atomics_ok_put(atomics_ok_box *box, t_u32 v);

/* Copy the value to *out and return T_TRUE once the mailbox is ready. */
t_bool atomics_ok_get(const atomics_ok_box *box, t_u32 *out);

#endif /* ATOMICS_OK_H */
