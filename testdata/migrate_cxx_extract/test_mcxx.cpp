/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "mcxx.hpp"

int main(void) {
    T_ASSERT(mcxx_add_clamped(3U, 4U, 10U) == 7U);
    T_ASSERT(mcxx_add_clamped(8U, 9U, 10U) == 10U);
    T_ASSERT(mcxx::compute_scaled(2U, 3U, 2U, 20U) == 10U);
    T_ASSERT(mcxx::compute_scaled(6U, 6U, 3U, 20U) == 20U);
    return 0;
}
