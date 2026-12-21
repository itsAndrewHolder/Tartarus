/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomics_ok.h"

int main(void)
{
    atomics_ok_box box;
    t_u32 v = t_nondet_u32();
    t_u32 got = 0U;

    atomics_ok_init(&box);
    t_assert((atomics_ok_get(&box, &got) == T_FALSE) ? T_TRUE : T_FALSE);
    atomics_ok_put(&box, v);
    t_assert((atomics_ok_get(&box, &got) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((got == v) ? T_TRUE : T_FALSE);
    return 0;
}
