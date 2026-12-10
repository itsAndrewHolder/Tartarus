#ifndef TARTARUS_WIRE_H
#define TARTARUS_WIRE_H

/*
 * Tartarus endian-exact wire primitives (CP 6.2), defined in
 * core/t_rtmath/t_rtmath.c. Each reads or writes exactly the named number of
 * bytes at p, one byte at a time through t_u8, so it never depends on the
 * host's byte order, alignment or aliasing. Precondition (the caller's, not
 * checked at run time): p is not null and points at that many bytes. None
 * can fail and none calls out of line (each is @tartarus-hot, checked by
 * L4-asm-check); CBMC proves the round trip, the byte positions and that no
 * byte outside the target changes (core/t_rtmath/formal_t_rtmath.c).
 */

#include <tartarus_types.h>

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

#endif /* TARTARUS_WIRE_H */
