/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "clamp.h"

int main(void)
{
    t_u32 a = clamp_max(3U, 10U);
    t_u32 b = clamp_max(30U, 10U);

    t_emit_u32("clamp_a", a);
    t_emit_u32("clamp_b", b);
    return ((a == 3U) && (b == 10U)) ? 0 : 1;
}
