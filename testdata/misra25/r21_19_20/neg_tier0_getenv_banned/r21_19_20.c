/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_19_20.h"
#include <stdlib.h>

t_bool r21_19_20_present(void)
{
    const char *p = getenv("LANG");
    return (p != NULL) ? T_TRUE : T_FALSE;
}
