/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fmcflag.h"

int main(void) {
    t_assert(fmcflag_inc(1U) == 2U);
    return 0;
}
