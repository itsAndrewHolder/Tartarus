/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason="C17 _Static_assert and line comments" */
#include "d17.h"

// C17 test
int main(void) {
    t_assert(d17_add(3U, 4U) == 7U);
    t_assert(d17_add(0U, 0U) == 0U);
    return 0;
}
