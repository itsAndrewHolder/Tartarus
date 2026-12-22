/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#ifndef DCXX17_HPP
#define DCXX17_HPP

extern "C" {
#include "tartarus.h"
}

namespace dcxx17 {

template <typename T>
constexpr T clamp_val(T v, T lo, T hi) noexcept {
    return (v < lo) ? lo : ((v > hi) ? hi : v);
}

class Accumulator {
public:
    explicit Accumulator(t_u32 limit) noexcept;
    t_u32 add(t_u32 delta) noexcept;
    t_u32 value() const noexcept;

private:
    t_u32 limit_;
    t_u32 total_;
};

} // namespace dcxx17

#endif
