/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_PRNG_H
#define T_PRNG_H

#include "t_u64.h"

/* Caller-owned PCG32 XSH-RR state. Fields are private. Seed before use.
 * NULL generators ignore writes and return zero. Unsuitable for cryptography. */
typedef struct t_prng_s {
    t_u64 state;
    t_u64 inc;
} t_prng_t;

/* Select a sequence using the low 63 stream bits and all 64 seed bits. */
void t_prng_seed(t_prng_t *p, t_u64 seed, t_u64 stream);

/* Return the next word and advance one step. */
t_u32 t_prng_u32(t_prng_t *p);

/* Uniform sample in [0, bound). Zero bound returns zero without drawing. */
t_u32 t_prng_below(t_prng_t *p, t_u32 bound);

/* Fill disjoint writable storage low byte first. Discard unused final bytes.
 * NULL storage or zero length consumes no words. */
void t_prng_fill(t_prng_t *p, t_bytes_mut_t bytes);

/* Skip delta words in logarithmic time. */
void t_prng_advance(t_prng_t *p, t_u64 delta);

#endif
