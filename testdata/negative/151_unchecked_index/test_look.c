/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "look.h"

int main(void)
{
    t_u32 i;
    t_u32 sum = 0U;

    for (i = 0U; i < 16U; i++) {
        sum += look_at(i);
    }
    t_emit_u32("sum", sum);
    return (sum == 329U) ? 0 : 1;
}
