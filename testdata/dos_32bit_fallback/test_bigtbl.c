/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "bigtbl.h"

int main(void)
{
    t_u32 total = bigtbl_sum(4U);
    t_u32 first = (t_u32)bigtbl_get(0U);
    t_u32 mid = (t_u32)bigtbl_get(32000UL);
    t_u32 tail = (t_u32)bigtbl_get(64000UL);
    t_emit_u32("bigtbl_sum", total);
    t_emit_u32("bigtbl_first", first);
    if ((total != 10U) || (first != 3U) || (mid != 5U) || (tail != 7U)) {
        return 1;
    }
    return 0;
}
