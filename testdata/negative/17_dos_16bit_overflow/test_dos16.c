#include "dos16.h"

int main(void)
{
    t_u32 r;

    r = dos16_scale(100U);
    if (r == (t_u32)0U) {
        return 1;
    }
    t_emit_u32("scaled", r);
    return 0;
}
