/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_14.h"

int main(void)
{
    t_u32 value = d4_14_run();
    t_assert(value == 1U);
    return (value == 1U) ? 0 : 1;
}
