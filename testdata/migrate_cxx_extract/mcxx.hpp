/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#ifndef MCXX_HPP
#define MCXX_HPP

extern "C" {
#include "tartarus.h"
}

/* Pure C89-compatible arithmetic helper */
t_u32 mcxx_add_clamped(t_u32 a, t_u32 b, t_u32 cap);

namespace mcxx {

template <typename T>
constexpr T scale_clamp(T v, T factor, T cap) noexcept {
    const T prod = v * factor;
    return (prod > cap) ? cap : prod;
}

t_u32 compute_scaled(t_u32 a, t_u32 b, t_u32 factor, t_u32 cap) noexcept;

} /* namespace mcxx */

#endif /* MCXX_HPP */
