/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ASM_FRAME_H
#define ASM_FRAME_H

#include "tartarus.h"

/* Stores v in dst[0] to dst[n - 1] and returns n. Isolated assembly for each
 * CPU (asm_fill.*, CP 9.14a); asm_writes in tartarus.json says what it may write. */
t_u32 t_frame_fill(t_u32 *dst, t_u32 n, t_u32 v);

/* Returns the last of two words that t_frame_fill filled with v. */
t_u32 t_frame_second(t_u32 v);

/* Returns the word behind two that t_frame_fill filled with v, which is 7 before. */
t_u32 t_frame_behind(t_u32 v);

#endif /* ASM_FRAME_H */
