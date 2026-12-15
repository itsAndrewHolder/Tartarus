/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments; strcmp is a Tier 0-only ban" */
#include <string.h>
#include "banned.h"

// C99 line comment: Tier 1 may compare strings with strcmp

t_bool banned_same(const char *a, const char *b)
{
    return (strcmp(a, b) == 0) ? T_TRUE : T_FALSE;
}
