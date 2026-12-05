/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "c23kw.h"

int main(void)
{
    t_u32 a = c23kw_low_bit(3U);
    t_u32 b = c23kw_low_bit(2U);

    t_emit_u32("c23kw_a", a);
    t_emit_u32("c23kw_b", b);
    return ((a == 1U) && (b == 0U)) ? 0 : 1;
}
