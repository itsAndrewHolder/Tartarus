/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r22_4_6.h"

int main(void)
{
    t_u32 n = r22_4_6_eof_negative();
    t_assert(n == 1U);
    return (n == 1U) ? 0 : 1;
}
