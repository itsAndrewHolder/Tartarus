/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 negative fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#include "stack_chain_host.h"

int main(void)
{
    t_u64n v;

    v = stack_chain_host_entry(1UL);
    t_assert(v > 0UL);
    return 0;
}
