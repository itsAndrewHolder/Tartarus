/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Check borrowed library storage outside Tier 0" */
#include "r21_19_20.h"
#include <string.h>

t_bool r21_19_20_present(void)
{
    const char *p = strerror(1);
    (void)strerror(2);
    return (p[0] != '\0') ? T_TRUE : T_FALSE;
}
