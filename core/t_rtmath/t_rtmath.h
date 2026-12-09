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

/*
 * Bit primitives (CP 6.3), declared for consumers in tartarus.h and repeated
 * here for the 8.7 header-API scope. The field helpers need width in 1..32
 * and lsb + width <= 32: out of range is a t_assert failure (a trap on every
 * lane), and where an assert does not stop execution the helper returns x
 * unchanged. Each is @tartarus-hot (no out-of-line call, checked by
 * L4-asm-check) and CBMC-proven equal to a bitwise loop reference
 * (core/t_rtmath/formal_t_rtmath.c).
 */
/* Return bits lsb..lsb+width-1 of x, shifted down to bit 0. */
t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width);

/* Return x with bits lsb..lsb+width-1 replaced by the low width bits of v. */
t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v);

/* Count leading zero bits of x; t_clz_u32(0) is 32. */
t_u32 t_clz_u32(t_u32 x);

/* Count trailing zero bits of x; t_ctz_u32(0) is 32. */
t_u32 t_ctz_u32(t_u32 x);

/* Count the set bits of x. */
t_u32 t_popcnt_u32(t_u32 x);

/*
 * Non-aliasing primitives (CP 6.7). t_ranges_disjoint is declared for
 * consumers in tartarus.h and repeated here for the 8.7 header-API scope.
 */
/*
 * Return T_TRUE when [a_off, a_off + a_len) and [b_off, b_off + b_len),
 * offsets within one caller-known object, share no element; an empty range
 * is disjoint from every range. It never wraps.
 */
t_bool t_ranges_disjoint(t_u32 a_off, t_u32 a_len, t_u32 b_off, t_u32 b_len);

/*
 * Add src[i] into dst[i] mod 2^32 for i in 0..n-1 (the CP 6.7 demonstration
 * of the non-aliasing promise). dst and src are elements dst_off and src_off
 * of one caller array, and the two n-element ranges must not overlap: the
 * entry t_assert checks it. A caller with two separate arrays passes
 * dst_off 0 and src_off n; CBMC proves those are separate objects. Both
 * pointers carry @tartarus-restrict, so `tartarus export --std c99
 * --restrict` qualifies them with the C99 restrict qualifier.
 */
void t_rtmath_vec_add_u32(t_u32 * /* @tartarus-restrict */ dst,
                          const t_u32 * /* @tartarus-restrict */ src,
                          t_u32 dst_off, t_u32 src_off, t_u32 n);

#endif /* T_RTMATH_H */
