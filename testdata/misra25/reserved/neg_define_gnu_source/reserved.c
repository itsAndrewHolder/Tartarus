/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#define _GNU_SOURCE
#include "reserved.h"

t_u32 reserved_value(t_u32 input)
{
    t_assert(input < 1000U);
    return input;
}
