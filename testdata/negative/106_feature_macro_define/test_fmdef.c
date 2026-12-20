/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fmdef.h"

int main(void) {
    t_assert(fmdef_inc(1U) == 2U);
    return 0;
}
