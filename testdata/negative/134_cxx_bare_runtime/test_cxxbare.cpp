/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "cxxbare.hpp"

int main(void) {
    cxxbare::Accumulator acc(10U);
    t_assert(acc.value() == 0U);
    t_assert(acc.add(4U) == 4U);
    t_assert(acc.add(20U) == 10U);
    t_assert(acc.value() == 10U);
    t_assert(cxxbare::clamp_val<t_u32>(5U, 1U, 9U) == 5U);
    t_assert(cxxbare::clamp_val<t_u32>(0U, 1U, 9U) == 1U);
    t_assert(cxxbare::clamp_val<t_u32>(99U, 1U, 9U) == 9U);
    return 0;
}
