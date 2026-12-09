/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_RTMATH_H
#define T_RTMATH_H

#include "tartarus.h"

/* Compute (a + b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);

/* Compute (a - b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);

/* Compute (a * b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);

/* Rotate 32-bit unsigned word x left by (n & 31) bits. */
t_u32 t_rotl_u32(t_u32 x, t_u32 n);

/* Rotate 32-bit unsigned word x right by (n & 31) bits. */
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

/*
 * Endian-exact wire primitives (CP 6.2), declared for consumers in
 * tartarus_wire.h and repeated here because this slice header is the public
 * API that scopes the Tier 0 8.7 disapplication, as for the helpers above.
 * Each needs p non-null and pointing at the 2 or 4 bytes named.
 */
/* Read a 16-bit unsigned value stored little-endian at p[0..1]. */
t_u16 t_le16_read(const t_u8 *p);

/* Store v little-endian at p[0..1]. */
void t_le16_write(t_u8 *p, t_u16 v);

/* Read a 32-bit unsigned value stored little-endian at p[0..3]. */
t_u32 t_le32_read(const t_u8 *p);

/* Store v little-endian at p[0..3]. */
void t_le32_write(t_u8 *p, t_u32 v);

/* Read a 16-bit unsigned value stored big-endian at p[0..1]. */
t_u16 t_be16_read(const t_u8 *p);

/* Store v big-endian at p[0..1]. */
void t_be16_write(t_u8 *p, t_u16 v);

/* Read a 32-bit unsigned value stored big-endian at p[0..3]. */
t_u32 t_be32_read(const t_u8 *p);

/* Store v big-endian at p[0..3]. */
void t_be32_write(t_u8 *p, t_u32 v);

#endif /* T_RTMATH_H */
