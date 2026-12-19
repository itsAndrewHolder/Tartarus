/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Check borrowed library storage outside Tier 0" */
#include "r21_19_20.h"

int main(void)
{
    return (r21_19_20_present() == T_TRUE) ? 0 : 1;
}
