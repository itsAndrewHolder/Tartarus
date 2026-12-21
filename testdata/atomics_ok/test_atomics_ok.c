/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomics_ok.h"

int main(void)
{
    atomics_ok_box box;
    t_u32 got = 0U;
    t_bool early;
    t_bool ready;

    atomics_ok_init(&box);
    early = atomics_ok_get(&box, &got);
    atomics_ok_put(&box, 42U);
    ready = atomics_ok_get(&box, &got);
    t_assert(((early == T_FALSE) && (ready == T_TRUE) && (got == 42U)) ? T_TRUE : T_FALSE);
    t_emit_u32("atomics_ok_got", got);
    return ((early == T_FALSE) && (ready == T_TRUE) && (got == 42U)) ? 0 : 1;
}
