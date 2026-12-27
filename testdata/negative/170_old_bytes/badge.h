/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef BADGE_H
#define BADGE_H

#include "tartarus.h"

enum { BADGE_NAME = 8 };

/* A checksum over n bytes. */
t_u32 badge_sum(const t_u8 *bytes, t_u32 n);

/* The checksum of a badge with this name, of which it holds the first
 * BADGE_NAME bytes. */
t_u32 badge_seal(t_bytes_t name);

#endif /* BADGE_H */
