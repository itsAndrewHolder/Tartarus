/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef TRO_H
#define TRO_H

#include "tartarus.h"

/*
 * Returns the sum modulo 2^32 of the n bytes at p (t_wrap_add_u32); 0 when
 * n is 0. p must point to at least n readable bytes.
 */
t_u32 t_tro_sum(const t_u8 *p, t_u32 n);

#endif /* TRO_H */
