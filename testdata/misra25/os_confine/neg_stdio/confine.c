/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <stdio.h>
#include "confine.h"

t_u32 confine_eof_negative(void)
{
    return (EOF < 0) ? 1U : 0U;
}
