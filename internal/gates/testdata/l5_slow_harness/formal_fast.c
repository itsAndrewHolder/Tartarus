/* CP 7.19f fixture: the fast harness. One round on a constant input: CBMC
 * constant-propagates it and finishes at once. */
#include "t_slow.h"

int main(void)
{
    unsigned long x = t_slow_mix(1UL, 1U);

    __CPROVER_assert(x == ((2654435761UL) ^ (2654435761UL >> 7)), "one round of 1");
    return 0;
}
