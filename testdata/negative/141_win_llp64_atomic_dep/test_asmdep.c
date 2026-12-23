/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asmdep.h"

int main(void)
{
    t_atomic_u32 word;

    t_atomic_u32_init(&word, 1U);
    return (asmdep_address(&word) != 0UL) ? 0 : 1;
}
