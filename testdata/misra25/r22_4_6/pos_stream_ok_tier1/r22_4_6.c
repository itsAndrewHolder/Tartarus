/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Handle streams outside Tier 0" */
#include "r22_4_6.h"
#include <stdio.h>

t_u64n r22_4_6_run(t_u64n n)
{
    FILE *stream = fopen("/dev/null", "w");
    t_assert(stream != NULL);
    if (stream != NULL) {
        (void)fputs("x", stream);
        (void)fclose(stream);
        stream = NULL;
    }
    return n;
}
