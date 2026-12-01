#include "calc.h"

int main(void)
{
    t_u32 out;

    out = calc_step(10UL);
    if (out == 0UL) {
        return 1;
    }
    t_emit_u32("calc_out", out);
    return 0;
}
