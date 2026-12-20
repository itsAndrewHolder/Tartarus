/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_9.h"

int main(void)
{
    t_i32 v = d4_9_double(21);
    t_assert(v == 42);
    return (v == 42) ? 0 : 1;
}
