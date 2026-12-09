/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict fixture (no MISRA claim)" */
#include "d23.h"

// C23 test
int main(void) {
    t_u32 v = 4U;
    t_u32 hi = 2'000U;
    t_assert(d23_check(nullptr) == 0U);
    t_assert(d23_check(&v) == 14U);
    t_assert(d23_check(&hi) == 1'000U);
    return 0;
}
