/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Release memory outside Tier 0" */
#include "r22_2.h"

int main(void)
{
    return (r22_2_run((t_u64n)7UL) == (t_u64n)7UL) ? 0 : 1;
}
