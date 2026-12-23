/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef FAILEDCAS_H
#define FAILEDCAS_H

#include "t_atomic.h"

/* What the two threads share. */
typedef struct failedcas_s {
    t_atomic_u32 gate;
    t_atomic_u32 done;
    t_u32 payload;
} failedcas_t;

/* Zeroes the box before it is shared. */
void failedcas_init(failedcas_t *box);

/* Writes the payload, fails to publish it, then sets done. */
void failedcas_write(failedcas_t *box);

/* Reads the payload once the caller saw done. */
t_u32 failedcas_read(const failedcas_t *box);

#endif /* FAILEDCAS_H */
