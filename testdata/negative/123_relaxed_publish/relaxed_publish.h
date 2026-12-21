/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef RELAXED_PUBLISH_H
#define RELAXED_PUBLISH_H

#include "tartarus.h"
#include "t_atomic.h"

/* Caller-owned mailbox: one value handed to a reader behind a ready flag. */
typedef struct relaxed_publish_box_s {
    t_u32 data;
    t_atomic_u32 ready;
} relaxed_publish_box;

/* Empty the mailbox before it is shared. */
void relaxed_publish_init(relaxed_publish_box *box);

/* Store v and mark the mailbox ready. */
void relaxed_publish_put(relaxed_publish_box *box, t_u32 v);

/* Copy the value to *out and return T_TRUE once the mailbox is ready. */
t_bool relaxed_publish_get(const relaxed_publish_box *box, t_u32 *out);

#endif /* RELAXED_PUBLISH_H */
