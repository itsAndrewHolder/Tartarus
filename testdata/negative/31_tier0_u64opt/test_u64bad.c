/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "u64bad.h"

int main(void) {
    T_ASSERT(u64bad_one(1U) == 2U);
    return 0;
}
