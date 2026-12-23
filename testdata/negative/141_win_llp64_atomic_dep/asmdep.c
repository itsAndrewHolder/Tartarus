/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asmdep.h"

unsigned long asmdep_address(const t_atomic_u32 *word)
{
    t_assert(word != NULL);
    return (unsigned long)word;
}
