/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "evenly.h"

#define EVENLY_ODD 1U

int main(void)
{
    t_u32 n; /* any value: a harness need not set it */
    if (n & EVENLY_ODD) {
        goto odd;
    }
    t_assert((evenly_low(n) == n) ? T_TRUE : T_FALSE);
odd:
    return 0;
}
