/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "ratch.h"

int main(void)
{
    t_u32 a;
    t_u32 b;

    a = ratch_step_a(10UL);
    b = ratch_step_b(10UL);
    if ((a != 65UL) || (b != 120UL)) {
        return 1;
    }
    t_emit_u32("ratch_a", a);
    t_emit_u32("ratch_b", b);
    return 0;
}
