/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef HL_H
#define HL_H

#include "tartarus.h"

/* Returns a + b modulo 2^32 (t_wrap_add_u32). */
t_u32 t_hl_add(t_u32 a, t_u32 b);

#endif /* HL_H */
