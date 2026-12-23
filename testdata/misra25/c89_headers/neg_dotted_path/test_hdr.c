/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <./stdint.h>
#include "hdr.h"

int main(void)
{
    t_u32 n = hdr_one();
    t_assert(n == 1U);
    return (n == 1U) ? 0 : 1;
}
