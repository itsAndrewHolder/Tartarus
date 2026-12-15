/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r21_13.h"
#include <ctype.h>

t_bool r21_13_is_digit(char c)
{
    return (isdigit(c) != 0) ? T_TRUE : T_FALSE;
}
