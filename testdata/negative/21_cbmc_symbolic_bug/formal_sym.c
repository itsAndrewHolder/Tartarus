#include "sym.h"

int main(void)
{
    t_u32 x = t_nondet_u32();
    (void)sym_clamp(x);
    return 0;
}
