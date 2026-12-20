/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Handle streams outside Tier 0" */
#include "r22_4_6.h"

int main(void)
{
    return (r22_4_6_run((t_u64n)7UL) == (t_u64n)7UL) ? 0 : 1;
}
