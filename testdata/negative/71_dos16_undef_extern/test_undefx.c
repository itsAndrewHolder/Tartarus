/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "undefx.h"

int main(void)
{
    t_i32 got = undefx_compute(2L);

    t_emit_i32("undefx_got", got);
    return (got == 3L) ? 0 : 1;
}
