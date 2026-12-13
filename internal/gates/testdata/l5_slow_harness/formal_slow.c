/* CP 7.19f fixture: the deliberately slow harness. Sixteen rounds of a
 * 32-bit multiply on two free inputs, then injectivity: true (every step is
 * a bijection) but an equivalence-style query that is hard for the SAT
 * back end, so real CBMC runs far past a share of any formal timeout. The
 * unit tests stand in a fake cbmc that sleeps on this file name. */
#include "t_slow.h"

unsigned long nondet_ulong(void);

int main(void)
{
    unsigned long a = nondet_ulong() & 0xFFFFFFFFUL;
    unsigned long b = nondet_ulong() & 0xFFFFFFFFUL;

    __CPROVER_assume(a != b);
    __CPROVER_assert(t_slow_mix(a, 16U) != t_slow_mix(b, 16U), "mix is injective");
    return 0;
}
