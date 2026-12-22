/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=gnu++17_linux */
#ifndef DGNUXX17_HPP
#define DGNUXX17_HPP

extern "C" {
#include "tartarus.h"
}

namespace dgnuxx17 {

template <typename T>
constexpr T bounded_add(T a, T b, T cap) noexcept {
    return (a >= cap) ? cap : ((b > (cap - a)) ? cap : static_cast<T>(a + b));
}

class Counter {
public:
    explicit Counter(t_u32 cap) noexcept;
    t_u32 step(t_u32 n) noexcept;
    t_u32 get() const noexcept;

private:
    t_u32 cap_;
    t_u32 cur_;
};

} // namespace dgnuxx17

#endif
