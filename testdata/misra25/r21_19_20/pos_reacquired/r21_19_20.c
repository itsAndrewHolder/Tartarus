/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Check borrowed library storage outside Tier 0" */
#include "r21_19_20.h"
#include <string.h>

t_u64n r21_19_20_count(void)
{
    const char *p = strerror(1);
    char first = p[0];
    p = strerror(2);
    return ((first != '\0') && (p[0] != '\0')) ? (t_u64n)2UL : (t_u64n)0UL;
}
