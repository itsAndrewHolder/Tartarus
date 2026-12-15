/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_9.h"

#define D4_9_TWICE(x) ((x) * 2)

t_i32 d4_9_double(t_i32 value)
{
    return D4_9_TWICE(value);
}
