/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_unordered.h"

int main(void)
{
    t_u32 v = t_nondet_u32();

    t_assert((atomic_unordered_run(v) == t_wrap_add_u32(v, v)) ? T_TRUE : T_FALSE);
    return 0;
}
