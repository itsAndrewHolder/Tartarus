/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "banned.h"

t_bool banned_same(const char *a, const char *b)
{
    return (strcmp(a, b) == 0) ? T_TRUE : T_FALSE;
}
