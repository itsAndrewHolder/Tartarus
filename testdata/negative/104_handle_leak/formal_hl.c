/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "hl.h"

/* CBMC proof for the CP 8.21a fixture: t_hl_add wraps modulo 2^32. */
int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32();

    t_assert((t_wrap_sub_u32(t_hl_add(a, b), a) == b) ? T_TRUE : T_FALSE);
    return 0;
}
