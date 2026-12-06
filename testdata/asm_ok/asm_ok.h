/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ASM_OK_H
#define ASM_OK_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Returns a + b modulo 2^32. Defined in asm_add.x86_64.S (isolated assembly, CP 3.4). */
t_u32 t_asm_add32(t_u32 a, t_u32 b);

/* Returns 2 * a modulo 2^32, computed through t_asm_add32. */
t_u32 t_asm_double(t_u32 a);

#ifdef __cplusplus
}
#endif

#endif /* ASM_OK_H */
