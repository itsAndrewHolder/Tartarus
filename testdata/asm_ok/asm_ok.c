/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_ok.h"
t_u32 t_asm_double(t_u32 a)
{
    return t_asm_add32(a, a);
}
