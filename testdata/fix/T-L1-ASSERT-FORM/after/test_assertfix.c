/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "assertfix.h"

int main(void)
{
    t_u8 l = assertfix_low(0x1234U);
    t_u8 p = assertfix_pick(0x5678U);
    t_assert(l == 0x34U);
    t_assert(p == 0x78U);
    return ((l == 0x34U) && (p == 0x78U)) ? 0 : 1;
}
