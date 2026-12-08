/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "mcxx.hpp"

/* Pure arithmetic function that compiles cleanly as strict C89. */
t_u32 mcxx_add_clamped(t_u32 a, t_u32 b, t_u32 cap) {
    t_u32 sum;
    t_assert(a <= 1000U);
    t_assert(b <= 1000U);
    sum = a + b;
    if (sum > cap) {
        return cap;
    }
    return sum;
}

namespace mcxx {

/* Template user that requires C++17 and cannot compile as C89. */
t_u32 compute_scaled(t_u32 a, t_u32 b, t_u32 factor, t_u32 cap) noexcept {
    const t_u32 base = mcxx_add_clamped(a, b, cap);
    return scale_clamp<t_u32>(base, factor, cap);
}

} /* namespace mcxx */
