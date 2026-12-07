/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="64-bit division fixture" */
#include "t_hot.h"

/* @tartarus-hot */
unsigned long long t_hot_div(unsigned long long a, unsigned long long b)
{
    return a / b;
}
