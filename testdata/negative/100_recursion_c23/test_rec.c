/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict recursion ban fixture (CP 7.7, Q22)" */
#include "rec.h"

int main(void) {
    constexpr t_u32 three = 3U;
    t_assert(rec_sum(nullptr) == 0U);
    t_assert(rec_sum(&three) == 6U);
    t_assert(rec_even(4U) == 1U);
    t_assert(rec_odd(4U) == 0U);
    return 0;
}
