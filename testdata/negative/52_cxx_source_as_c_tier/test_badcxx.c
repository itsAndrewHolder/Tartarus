/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=c17_strict */
#include "badcxx.h"

int main(void) {
    T_ASSERT(badcxx_inc(1U) == 2U);
    return 0;
}
