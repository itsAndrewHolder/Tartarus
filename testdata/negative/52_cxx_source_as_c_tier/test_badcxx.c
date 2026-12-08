/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=c17_strict */
#include "badcxx.h"

int main(void) {
    t_assert(badcxx_inc(1U) == 2U);
    return 0;
}
