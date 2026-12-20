/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <stdio.h>
#include "r22_4_6.h"

t_u32 r22_4_6_eof_negative(void)
{
    return (EOF < 0) ? 1U : 0U;
}
