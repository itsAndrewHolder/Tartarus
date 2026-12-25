/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "idle.h"

int main(void)
{
    const t_u32 v = t_nondet_u32();

    t_assert((idle_next(v) <= 7U) ? T_TRUE : T_FALSE);
    return 1;
}
