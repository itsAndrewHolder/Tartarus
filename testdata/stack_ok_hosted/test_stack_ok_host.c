/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Hosted LP64 positive fixture exercising the 16384-byte hosted cumulative stack ceiling" */
#include "stack_ok_host.h"

int main(void)
{
    t_u64n p2;
    t_u64n entry_v;

    p2 = stack_ok_host_part2(5UL);
    entry_v = stack_ok_host_entry(1UL);
    t_assert(p2 == 78UL);
    t_assert(entry_v == 108UL);
    return 0;
}
