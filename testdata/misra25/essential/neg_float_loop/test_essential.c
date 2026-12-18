/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    t_u32 n = essential_steps();

    t_assert(n == 4U);
    return (n == 4U) ? 0 : 1;
}
