/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "dcxx17.hpp"

int main(void) {
    dcxx17::Accumulator acc(10U);
    T_ASSERT(acc.value() == 0U);
    T_ASSERT(acc.add(4U) == 4U);
    T_ASSERT(acc.add(20U) == 10U);
    T_ASSERT(acc.value() == 10U);
    T_ASSERT(dcxx17::clamp_val<t_u32>(5U, 1U, 9U) == 5U);
    T_ASSERT(dcxx17::clamp_val<t_u32>(0U, 1U, 9U) == 1U);
    T_ASSERT(dcxx17::clamp_val<t_u32>(99U, 1U, 9U) == 9U);
    return 0;
}
