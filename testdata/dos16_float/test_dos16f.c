/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "dos16f.h"

int main(void)
{
    t_i16 even = dos16f_avg2(4L, 4L);
    t_i16 trunc = dos16f_avg2(7L, 10L);
    t_i16 neg = dos16f_avg2(-9L, 4L);

    t_emit_i32("dos16f_even", (t_i32)even);
    t_emit_i32("dos16f_trunc", (t_i32)trunc);
    t_emit_i32("dos16f_neg", (t_i32)neg);
    if ((even != (t_i16)4) || (trunc != (t_i16)8) || (neg != (t_i16)(-2))) {
        return 1;
    }
    return 0;
}
