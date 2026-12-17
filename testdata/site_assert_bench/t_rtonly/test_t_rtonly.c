/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_rtonly.h"

int main(void)
{
    if (t_rtonly_ready((t_u32)1U) != T_TRUE) {
        return 1;
    }
    t_emit_u32("ready", (t_u32)1U);
    return 0;
}
