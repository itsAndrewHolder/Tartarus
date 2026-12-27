/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TAG_H
#define TAG_H

#include "tartarus.h"

/* What stands on a parcel: its kind, and its weight in grams. */
typedef struct {
    t_u8 kind;
    t_u32 weight;
} tag_t;

/* Write the tag of a parcel into out and return how many bytes it took;
 * 0 when out is too small. */
t_u32 tag_write(t_bytes_mut_t out, t_u8 kind, t_u32 weight);

#endif /* TAG_H */
