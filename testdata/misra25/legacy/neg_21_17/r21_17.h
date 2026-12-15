/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R21_17_H
#define R21_17_H

#include "tartarus.h"

/* Copy n bytes from src to dst; both must hold at least n bytes. */
void r21_17_copy(t_u8 *dst, const t_u8 *src, t_u32 n);

#endif
