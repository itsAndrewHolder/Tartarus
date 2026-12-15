/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "banned.h"

t_bool banned_is_hello(const char *s)
{
    return (memcmp(s, "hello", 5U) == 0) ? T_TRUE : T_FALSE;
}
