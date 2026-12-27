/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef PARCEL_H
#define PARCEL_H

#include "tartarus.h"

enum { PARCEL_BYTES = 5, PARCEL_NAME = 8 };

/* What stands on a parcel: its kind, and its weight in grams. */
typedef struct {
    t_u8 kind;
    t_u32 weight;
} parcel_t;

/* A checksum over n bytes. */
t_u32 parcel_sum(const t_u8 *bytes, t_u32 n);

/* Write the members one by one into out, the weight from its lowest byte on.
 * Returns PARCEL_BYTES, or 0 when out is too small. */
t_u32 parcel_write(t_bytes_mut_t out, const parcel_t *p);

/* A checksum over all bytes of the structure; equal parcels have equal ones. */
t_u32 parcel_image(t_u8 kind, t_u32 weight);

/* The checksum of the first PARCEL_NAME bytes of a name; a shorter one is
 * filled up with zeros. */
t_u32 parcel_seal(t_bytes_t name);

/* The same without the zeros. */
t_u32 parcel_mark(t_bytes_t name);

#endif /* PARCEL_H */
