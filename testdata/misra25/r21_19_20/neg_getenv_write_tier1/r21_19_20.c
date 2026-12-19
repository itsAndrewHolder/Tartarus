/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Check borrowed library storage outside Tier 0" */
#include "r21_19_20.h"
#include <stdlib.h>

t_bool r21_19_20_present(void)
{
    char *p = getenv("LANG");
    if (p != NULL) {
        p[0] = 'X';
    }
    return (p != NULL) ? T_TRUE : T_FALSE;
}
