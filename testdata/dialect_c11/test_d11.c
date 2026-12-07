/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 _Static_assert and line comments" */
#include "d11.h"

// C11 test
int main(void) {
    T_ASSERT(d11_add(3U, 4U) == 7U);
    T_ASSERT(d11_add(0U, 0U) == 0U);
    return 0;
}
