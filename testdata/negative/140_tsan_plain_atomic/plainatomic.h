/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef PLAINATOMIC_H
#define PLAINATOMIC_H

#include "t_atomic.h"

/* What the two threads share. ThreadSanitizer remembers four accesses for each
 * eight bytes: beside the word, the accesses to done would push the writer's out. */
typedef struct plainatomic_s {
    t_atomic_u32 word;
    t_u32 apart[2];
    t_atomic_u32 done;
} plainatomic_t;

/* Zeroes the box before it is shared. */
void plainatomic_init(plainatomic_t *box);

/* Stores the word with a relaxed operation, then sets done. */
void plainatomic_write(plainatomic_t *box);

/* Stores the word again without an atomic operation and returns it. */
t_u32 plainatomic_read(plainatomic_t *box);

#endif /* PLAINATOMIC_H */
