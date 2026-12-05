/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "ev.h"

int main(void)
{
    t_u32 r = ev_fn(2U);

    t_emit_u32("ev_r", r);
    return (r >= 2U) ? 0 : 1;
}
